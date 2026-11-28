package files

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chai2010/webp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register webp decoder for image.Decode

	_ "image/gif"  // register gif decoder for image.Decode
	_ "image/jpeg" // register jpeg decoder for image.Decode
	_ "image/png"  // register png decoder for image.Decode
)

// AllowedVariantWidths 是允许生成的缩放变体宽度白名单，
// 防止任意 ?w= 参数触发无限生成撑爆磁盘。
var AllowedVariantWidths = map[int]bool{320: true, 480: true, 640: true, 960: true, 1280: true, 1920: true}

// IsAllowedVariantWidth reports whether the requested variant width is allowed.
func IsAllowedVariantWidth(width int) bool {
	return AllowedVariantWidths[width]
}

var allowedImageContentTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/jpg":  ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

var allowedVideoContentTypes = map[string]string{
	"video/mp4":  ".mp4",
	"video/webm": ".webm",
}

var ErrInvalidImageType = errors.New("invalid image type")
var ErrInvalidAssetName = errors.New("invalid asset name")
var ErrInvalidAssetPath = errors.New("invalid asset path")
var ErrInvalidRemoteURL = errors.New("invalid remote image url")

var uuidAssetNamePattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[1-5][a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)

// AssetStore 只负责本地素材的 staging/permanent 两阶段存取。
// 远程素材下载已收敛到 /api/steam/proxy + 前端重新上传的单一路径，
// 这里不再持有出站 HTTP 客户端，避免维护一条没有生产调用的 SSRF 边界。
type AssetStore struct {
	baseDir string
}

func NewAssetStore(baseDir string) *AssetStore {
	return &AssetStore{
		baseDir: strings.TrimSpace(baseDir),
	}
}

// SaveToStaging writes an uploaded file to the staging directory and returns
// the permanent-path format (/assets/{gamePublicID}/{uuid}.{ext}). The actual
// file lives under {baseDir}/_staging/{uuid}.{ext} until MoveToPermanentWithStatus is called.
func (s *AssetStore) SaveToStaging(
	gamePublicID string,
	assetType string,
	assetName string,
	file io.Reader,
	contentType string,
) (string, error) {
	if !isAllowedAssetType(assetType) {
		return "", ErrInvalidAssetPath
	}
	extension, err := validateAssetContentType(assetType, contentType)
	if err != nil {
		return "", err
	}
	if !uuidAssetNamePattern.MatchString(strings.ToLower(strings.TrimSpace(assetName))) {
		return "", ErrInvalidAssetName
	}

	dir, err := normalizeAssetDirectory(gamePublicID)
	if err != nil {
		return "", err
	}

	var source io.Reader = file
	if assetType != "video" {
		data, err := ReadValidatedImage(file, -1, contentType)
		if err != nil {
			return "", err
		}
		source = bytes.NewReader(data)
	}

	stagingDir := filepath.Join(s.baseDir, "_staging", dir)
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return "", fmt.Errorf("create staging directory: %w", err)
	}

	filename := strings.ToLower(strings.TrimSpace(assetName)) + extension
	targetPath := filepath.Join(stagingDir, filename)
	temporary, err := os.CreateTemp(stagingDir, ".upload-*")
	if err != nil {
		return "", fmt.Errorf("create temporary staging file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	if _, err := copyWithinLimit(temporary, source, uploadLimit(assetType)); err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("write staging file: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return "", fmt.Errorf("close staging file: %w", err)
	}
	if err := os.Rename(temporaryPath, targetPath); err != nil {
		return "", fmt.Errorf("commit staging file: %w", err)
	}

	return "/" + filepath.ToSlash(filepath.Join("assets", dir, filename)), nil
}

// MoveToPermanentWithStatus moves a file from the staging directory to the
// permanent game-specific directory and reports whether a staging file was
// actually moved. Callers can use that bit to compensate if a later database
// operation fails. permanentPath is the /assets/{gamePublicID}/{filename} format.
func (s *AssetStore) MoveToPermanentWithStatus(permanentPath string, gamePublicID string) (string, bool, error) {
	dir, filename, err := parsePermanentAssetPath(permanentPath)
	if err != nil {
		return "", false, err
	}
	expectedDir, err := normalizeAssetDirectory(gamePublicID)
	if err != nil || dir != expectedDir {
		return "", false, ErrInvalidAssetPath
	}

	stagingFile := filepath.Join(s.baseDir, "_staging", dir, filename)
	permDir := filepath.Join(s.baseDir, dir)
	if err := os.MkdirAll(permDir, 0o755); err != nil {
		return "", false, fmt.Errorf("create permanent directory: %w", err)
	}

	permFile := filepath.Join(permDir, filename)

	// If already in permanent location, nothing to do.
	if _, err := os.Stat(permFile); err == nil {
		// Clean up staging file if it exists.
		_ = os.Remove(stagingFile)
		return "/" + filepath.ToSlash(filepath.Join("assets", dir, filename)), false, nil
	}

	// Move from staging to permanent.
	if err := os.Rename(stagingFile, permFile); err != nil {
		return "", false, fmt.Errorf("move staging to permanent: %w", err)
	}

	return "/" + filepath.ToSlash(filepath.Join("assets", dir, filename)), true, nil
}

// BaseDir returns the root directory for asset storage.
func (s *AssetStore) BaseDir() string {
	return s.baseDir
}

// CleanStaging deletes files in the staging directory that are older than maxAge.
func (s *AssetStore) CleanStaging(maxAge time.Duration) (int, error) {
	stagingDir := filepath.Join(s.baseDir, "_staging")
	if _, err := os.Stat(stagingDir); os.IsNotExist(err) {
		return 0, nil
	}

	cutoff := time.Now().Add(-maxAge)
	deleted := 0
	if err := filepath.WalkDir(stagingDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		if info.ModTime().Before(cutoff) {
			if err := os.Remove(path); err == nil {
				deleted++
			}
		}
		return nil
	}); err != nil {
		return deleted, fmt.Errorf("walk staging directory: %w", err)
	}
	removeEmptyDirectories(stagingDir)
	return deleted, nil
}

func (s *AssetStore) DeleteAsset(assetPath string) error {
	targetPath, err := s.resolveAssetPath(assetPath)
	if err != nil {
		return err
	}
	return os.Remove(targetPath)
}

// AssetExists treats invalid or escaped asset paths as missing so callers can safely prune
// stale database references without leaking filesystem traversal semantics back up the stack.
// It checks both the permanent location and the staging directory.
func (s *AssetStore) AssetExists(assetPath string) bool {
	targetPath, err := s.resolveAssetPath(assetPath)
	if err != nil {
		return false
	}
	if _, err := os.Stat(targetPath); err == nil {
		return true
	}
	stagingPath, err := s.StagingPath(assetPath)
	if err == nil {
		if _, err := os.Stat(stagingPath); err == nil {
			return true
		}
	}
	return false
}

// ValidatePermanentPath verifies that an asset path belongs to the supplied
// game directory and contains exactly one filename component.
func (s *AssetStore) ValidatePermanentPath(assetPath string, gamePublicID string) error {
	dir, _, err := parsePermanentAssetPath(assetPath)
	if err != nil {
		return err
	}
	expectedDir, err := normalizeAssetDirectory(gamePublicID)
	if err != nil || dir != expectedDir {
		return ErrInvalidAssetPath
	}
	return nil
}

// EnsureVariant returns the disk path to serve for assetPath at the given width.
// It lazily generates and permanently stores a WebP variant named
// <original-name>.w<width>.webp next to the original, and serves the original
// unchanged when the width is not allowed, the source is an animated GIF,
// decoding/resizing fails, or the original is already narrower than the target.
func (s *AssetStore) EnsureVariant(assetPath string, width int) (string, error) {
	originalPath, err := s.resolveAssetPath(assetPath)
	if err != nil {
		return "", err
	}
	if width <= 0 || !IsAllowedVariantWidth(width) || strings.EqualFold(filepath.Ext(originalPath), ".gif") {
		return originalPath, nil
	}

	variantPath := variantFilePath(originalPath, width)
	if _, err := os.Stat(variantPath); err == nil {
		return variantPath, nil
	}

	source, err := openImage(originalPath)
	if err != nil {
		return originalPath, nil
	}
	defer source.Close()

	img, _, err := image.Decode(source)
	if err != nil {
		return originalPath, nil
	}
	bounds := img.Bounds()
	if bounds.Dx() <= width {
		return originalPath, nil
	}

	resized := resizeToWidth(img, width)
	if err := writeWebPFile(variantPath, resized, 80); err != nil {
		return originalPath, nil
	}
	return variantPath, nil
}

// EnsureOriginalVariant returns a WebP copy at the source image's own width.
// The original file is never modified: it stays as the archive, and the derived
// WebP lives next to it as <name>.w<original-width>.webp.
// GIFs keep animation and are served as-is; an already-WebP original is reused.
func (s *AssetStore) EnsureOriginalVariant(assetPath string) (string, error) {
	originalPath, err := s.resolveAssetPath(assetPath)
	if err != nil {
		return "", err
	}
	switch strings.ToLower(filepath.Ext(originalPath)) {
	case ".webp", ".gif":
		return originalPath, nil
	}

	source, err := openImage(originalPath)
	if err != nil {
		return originalPath, nil
	}
	defer source.Close()

	img, _, err := image.Decode(source)
	if err != nil {
		return originalPath, nil
	}
	width := img.Bounds().Dx()
	if width <= 0 {
		return originalPath, nil
	}

	variantPath := variantFilePath(originalPath, width)
	if _, err := os.Stat(variantPath); err == nil {
		return variantPath, nil
	}
	if err := writeWebPFile(variantPath, img, 90); err != nil {
		return originalPath, nil
	}
	return variantPath, nil
}

func variantFilePath(originalPath string, width int) string {
	ext := filepath.Ext(originalPath)
	base := strings.TrimSuffix(originalPath, ext)
	return fmt.Sprintf("%s.w%d.webp", base, width)
}

func openImage(path string) (*os.File, error) {
	return os.Open(path)
}

func resizeToWidth(src image.Image, width int) image.Image {
	srcBounds := src.Bounds()
	height := int(math.Round(float64(srcBounds.Dy()) * float64(width) / float64(srcBounds.Dx())))
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, srcBounds, draw.Over, nil)
	return dst
}

func writeWebPFile(path string, img image.Image, quality float32) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".variant-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	if err := webp.Encode(tmp, img, &webp.Options{Quality: quality}); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (s *AssetStore) resolveAssetPath(assetPath string) (string, error) {
	cleaned := strings.TrimSpace(assetPath)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || !strings.HasPrefix(cleaned, "assets/") {
		return "", os.ErrNotExist
	}

	relativeAssetPath := strings.TrimPrefix(cleaned, "assets/")
	targetPath := filepath.Join(s.baseDir, filepath.FromSlash(relativeAssetPath))
	relative, err := filepath.Rel(s.baseDir, targetPath)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", ErrInvalidRemoteURL
	}
	return targetPath, nil
}

func (s *AssetStore) StagingPath(assetPath string) (string, error) {
	dir, filename, err := parsePermanentAssetPath(assetPath)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.baseDir, "_staging", dir, filename), nil
}

func parsePermanentAssetPath(assetPath string) (string, string, error) {
	cleaned := strings.TrimPrefix(strings.TrimSpace(assetPath), "/")
	parts := strings.Split(cleaned, "/")
	if len(parts) != 3 || parts[0] != "assets" {
		return "", "", ErrInvalidAssetPath
	}
	if _, err := normalizeAssetDirectory(parts[1]); err != nil || parts[1] != strings.ToLower(parts[1]) {
		return "", "", ErrInvalidAssetPath
	}
	if parts[2] == "" || parts[2] == "." || parts[2] == ".." || strings.ContainsAny(parts[2], `/\\`) {
		return "", "", ErrInvalidAssetPath
	}
	return parts[1], parts[2], nil
}

func normalizeAssetDirectory(value string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" || trimmed == "." || trimmed == ".." || strings.ContainsAny(trimmed, `/\\`) {
		return "", ErrInvalidAssetPath
	}
	return trimmed, nil
}

func isAllowedAssetType(assetType string) bool {
	switch assetType {
	case "cover", "banner", "screenshot", "logo", "poster", "video":
		return true
	default:
		return false
	}
}

func uploadLimit(assetType string) int64 {
	if assetType == "video" {
		return MaxVideoUploadBytes
	}
	return MaxImageUploadBytes
}

func copyWithinLimit(destination io.Writer, source io.Reader, limit int64) (int64, error) {
	written, err := io.Copy(destination, io.LimitReader(source, limit+1))
	if err != nil {
		return written, err
	}
	if written > limit {
		return written, ErrUploadTooLarge
	}
	return written, nil
}

func removeEmptyDirectories(root string) {
	var directories []string
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && entry.IsDir() && path != root {
			directories = append(directories, path)
		}
		return nil
	})
	for index := len(directories) - 1; index >= 0; index-- {
		entries, err := os.ReadDir(directories[index])
		if err == nil && len(entries) == 0 {
			_ = os.Remove(directories[index])
		}
	}
}

func validateAssetContentType(assetType string, contentType string) (string, error) {
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	allowed := allowedImageContentTypes
	if assetType == "video" {
		allowed = allowedVideoContentTypes
	}
	if extension, ok := allowed[contentType]; ok {
		return extension, nil
	}

	if parsed, _, err := mime.ParseMediaType(contentType); err == nil {
		if extension, ok := allowed[parsed]; ok {
			return extension, nil
		}
	}

	return "", ErrInvalidImageType
}
