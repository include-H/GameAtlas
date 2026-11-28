type EpigraphLineType = 'cn' | 'en'

/**
 * 题记块（:::epigraph）内每一行的排版分类——判据与 WikiAltas 的
 * frontend/src/lib/epigraph.ts 对齐（值名沿用本仓历史命名）：
 * - 'cn'：中文行（含汉字、中英混排）→ 装饰大字（中译）
 * - 'en'：非中文原文（拉丁、日文、韩文、西里尔、希腊…）→ 小字（原文）
 *
 * 核心观感来自萌娘百科「使命召唤：无尽战争」词条：**外文原文小字、中文译文大字**，
 * 逐行交替。原文可能是日文、韩文、西里尔……不只拉丁——所以判定依据是
 * **这一行是不是中文**，而不是"是不是拉丁"。
 *
 * 两个历史 bug（两边都栽过，判据别退回去）：
 * ① 用「ASCII 字母数 > 中文字符数」判定 → "Sam Fisher 依然更激进了，"这类
 *    中英混排被误判成小字；
 * ② 只看 ASCII/CJK → 日文原文（假名+汉字混写）被当大字放大，与中译的
 *    字号对照消失。
 */

/** 明确的非中文书写系统：假名、韩文、西里尔、希腊、希伯来、阿拉伯、天城文、泰文。
 *  优先级高于汉字——日文行夹汉字，必须先靠假名认成日文，才能降到小字。 */
const NON_CHINESE_SCRIPT =
  // eslint-disable-next-line no-misleading-character-class -- 字符类按 Unicode 书写系统区间拆分，组合字符只作为区间边界
  /[぀-ヿㇰ-ㇿᄀ-ᇿ㄰-㆏가-힯Ѐ-ӿͰ-Ͽ֐-׿؀-ۿऀ-ॿ฀-๿]/

/** 汉字（含扩展 A、兼容汉字）。这是"中文行"的判据。 */
const HAN_SCRIPT = /[㐀-䶿一-鿿豈-﫿]/

/** 拉丁字母（含拉丁扩展 A/B、重音字符）。 */
const LATIN_SCRIPT = /[A-Za-zÀ-ɏḀ-ỿ]/

export function classifyEpigraphLine(line: string): EpigraphLineType {
  if (NON_CHINESE_SCRIPT.test(line)) return 'en'
  if (HAN_SCRIPT.test(line)) return 'cn'
  if (LATIN_SCRIPT.test(line)) return 'en'
  // 纯数字/符号行按大字处理（与原始实现一致）
  return 'cn'
}
