#!/usr/bin/env python3
"""对比 Qwen3 不同思考档位（reasoning_effort）的吞吐量，并落盘思考链明文。

用于观测本地 vLLM 部署的 Qwen3 系列（Qwen3.8-27B-FP8）：
- 每个思考档位重复多次取平均，对比 吞吐量 / 耗时 / 思考 vs 正文 token 占比
- 每次请求的 reasoning_content（思考链）与 content 原文单独保存到 results 目录，
  便于事后观测"最高档位思考"的实际思维过程

用法：
    python3 scripts/qwen3_thinking_compare.py                 # 默认 5 个档位 × 3 次
    python3 scripts/qwen3_thinking_compare.py --max-tokens 2048 --repeat 2
环境变量 / 参数：
    --api-url    默认 http://10.78.1.254:8000/v1/chat/completions
    --model      默认 Qwen3.8-27B-FP8
    --api-key    默认 sk-vllm-local
输出：
    thinking_compare_results.json   汇总统计
    results/<label>_<n>.json        每次请求的原始返回（含 reasoning_content）
"""
import argparse
import asyncio
import json
import os
import time

import aiohttp

DEFAULT_API_URL = "http://10.78.1.254:8000/v1/chat/completions"
DEFAULT_MODEL = "Qwen3.8-27B-FP8"
DEFAULT_API_KEY = "sk-vllm-local"
DEFAULT_MAX_TOKENS = 262144
DEFAULT_REPEAT = 3
TIMEOUT = 1200

TEST_PROMPT = """
一个 Windows 游戏沙箱（Rust + DLL 注入 + NT API hook）此前用 CreateRemoteThread 注入时游戏崩溃，团队归档结论"自研注入路线对真实游戏机制性失败"。判断路线是否真的不可行？给出：1) 对归档结论的看法 2) 调查思路 3) 替代方案方向。
"""


def _models_url(api_url: str) -> str:
    base = api_url.replace("/chat/completions", "")
    return base + "/v1/models"


async def list_models(api_url: str, api_key: str) -> list:
    """探测真实模型名，避免模型名不匹配导致请求静默失败。"""
    headers = {"Authorization": f"Bearer {api_key}"}
    try:
        async with aiohttp.ClientSession(timeout=aiohttp.ClientTimeout(total=15)) as session:
            async with session.get(_models_url(api_url), headers=headers) as resp:
                resp.raise_for_status()
                data = await resp.json()
                return [m.get("id") for m in data.get("data", [])]
    except Exception as e:
        return None  # 探测失败不阻断，交给调用方提示


async def send_request(
    session: aiohttp.ClientSession,
    api_url: str,
    model: str,
    api_key: str,
    reasoning_effort: str = None,
    enable_thinking: bool = False,
    max_tokens: int = DEFAULT_MAX_TOKENS,
    thinking_token_budget: int = None,
) -> dict:
    payload = {
        "model": model,
        "messages": [{"role": "user", "content": TEST_PROMPT}],
        "max_tokens": min(max_tokens, 262000),
        "stream": False,
    }
    if reasoning_effort is not None or enable_thinking:
        payload["chat_template_kwargs"] = {"enable_thinking": True}
    if reasoning_effort is not None:
        payload["reasoning_effort"] = reasoning_effort
    if thinking_token_budget is not None:
        payload["thinking_token_budget"] = thinking_token_budget

    headers = {
        "Content-Type": "application/json",
        "Authorization": f"Bearer {api_key}",
    }

    start = time.perf_counter()
    try:
        async with session.post(api_url, json=payload, headers=headers) as resp:
            data = await resp.json()
            elapsed = time.perf_counter() - start
            if resp.status >= 400:
                return {"success": False, "error": f"HTTP {resp.status}: {data}", "elapsed": elapsed}
            msg = data.get("choices", [{}])[0].get("message", {})
            content = msg.get("content", "")
            reasoning = msg.get("reasoning") or msg.get("reasoning_content") or ""
            usage = data.get("usage", {})
            reasoning_tokens = 0
            details = usage.get("completion_tokens_details") or {}
            if details.get("reasoning_tokens"):
                reasoning_tokens = details["reasoning_tokens"]
            elif reasoning:
                reasoning_tokens = len(reasoning) // 3
            return {
                "success": True,
                "elapsed": elapsed,
                "content": content,
                "reasoning": reasoning,
                "content_tokens": usage.get("completion_tokens", 0),
                "reasoning_tokens": reasoning_tokens,
                "prompt_tokens": usage.get("prompt_tokens", 0),
                "raw": data,
            }
    except Exception as e:
        return {"success": False, "error": repr(e), "elapsed": time.perf_counter() - start}


async def test_effort(
    label: str,
    api_url: str,
    model: str,
    api_key: str,
    reasoning_effort: str = None,
    enable_thinking: bool = False,
    repeat: int = DEFAULT_REPEAT,
    max_tokens: int = DEFAULT_MAX_TOKENS,
    results_dir: str = "results",
    thinking_token_budget: int = None,
):
    print(f"\n▶ 测试档位: {label}")
    results = []
    async with aiohttp.ClientSession(timeout=aiohttp.ClientTimeout(total=TIMEOUT)) as session:
        for i in range(repeat):
            print(f"  请求 {i+1}/{repeat}...", end="", flush=True)
            res = await send_request(session, api_url, model, api_key,
                                     reasoning_effort, enable_thinking, max_tokens,
                                     thinking_token_budget)
            if res["success"]:
                content = res["content"] or ""
                reasoning = res["reasoning"] or ""
                print(f" 完成 正文={len(content)}字 思考={len(reasoning)}字 "
                      f"{res['elapsed']:.2f}s (content_tok={res['content_tokens']}, "
                      f"reasoning_tok={res['reasoning_tokens']})")
                fname = os.path.join(results_dir, f"{label}_{i+1}.json")
                with open(fname, "w", encoding="utf-8") as f:
                    json.dump(res["raw"], f, ensure_ascii=False, indent=2)
                results.append(res)
            else:
                print(f" 失败: {res.get('error')}")
    if not results:
        return None

    total_elapsed = sum(r["elapsed"] for r in results)
    total_content_tok = sum(r["content_tokens"] for r in results)
    total_reasoning_tok = sum(r["reasoning_tokens"] for r in results)
    total_tok = total_content_tok + total_reasoning_tok
    n = len(results)
    first = results[0]
    return {
        "label": label,
        "avg_elapsed": total_elapsed / n,
        "avg_content_tokens": total_content_tok / n,
        "avg_reasoning_tokens": total_reasoning_tok / n,
        "avg_total_tokens": total_tok / n,
        "throughput_tok_per_s": total_tok / total_elapsed if total_elapsed else 0,
        "reasoning_ratio": total_reasoning_tok / total_tok if total_tok else 0,
        "sample_content": (first["content"] or "")[:300],
        "sample_reasoning": (first["reasoning"] or "")[:500],
    }


async def main():
    parser = argparse.ArgumentParser(description="对比 Qwen3 不同思考档位的性能")
    parser.add_argument("--api-url", default=DEFAULT_API_URL, help="vLLM API 端点")
    parser.add_argument("--model", default=DEFAULT_MODEL, help="模型名称（默认自动探测）")
    parser.add_argument("--api-key", default=DEFAULT_API_KEY, help="API Key")
    parser.add_argument("--max-tokens", type=int, default=DEFAULT_MAX_TOKENS, help="最大输出 token 数")
    parser.add_argument("--repeat", type=int, default=DEFAULT_REPEAT, help="每个档位重复次数")
    parser.add_argument("--no-probe", action="store_true", help="跳过 /v1/models 模型名探测")
    parser.add_argument("--only", default=None, help="只测单个档位: 关闭思考/思考_low/思考_medium/思考_xhigh_默认")
    parser.add_argument("--budget", type=int, default=8000, help="xhigh 档思考链 token 预算（thinking_token_budget）")
    args = parser.parse_args()

    print("=" * 60)
    print("Qwen3.8 思维链吞吐量对比测试")
    print(f"API: {args.api_url}")
    print(f"模型: {args.model}")
    print(f"Prompt 长度: {len(TEST_PROMPT)} 字符")
    print(f"每个档位重复 {args.repeat} 次，取平均")
    print("=" * 60)

    if not args.no_probe:
        print("\n[探测] 拉取 /v1/models ...", end=" ", flush=True)
        models = await list_models(args.api_url, args.api_key)
        if models is None:
            print("失败（服务不可达或超时）")
        else:
            print(f"成功，共 {len(models)} 个: {models}")
            if args.model not in models:
                print(f"[提示] 指定模型 {args.model!r} 不在列表，最接近的: {models[:3]}")
    else:
        models = None

    model = args.model
    if models and args.model not in models and len(models) == 1:
        model = models[0]
        print(f"[提示] 模型名自适应为: {model}")

    results_dir = "results"
    os.makedirs(results_dir, exist_ok=True)

    efforts = [
        ("关闭思考", None, False, None),
        ("思考_low", "low", True, None),
        ("思考_medium", "medium", True, None),
        ("思考_xhigh_默认", None, True, args.budget),
    ]
    if args.only:
        efforts = [e for e in efforts if e[0] == args.only]
        if not efforts:
            print(f"未知档位: {args.only}，可用: 关闭思考/思考_low/思考_medium/思考_xhigh_默认")
            return

    results = []
    for label, effort, thinking, budget in efforts:
        stat = await test_effort(
            label, args.api_url, model, args.api_key,
            effort, thinking, args.repeat, args.max_tokens, results_dir,
            thinking_token_budget=budget
        )
        if stat:
            results.append(stat)

    print("\n" + "=" * 60)
    print("对比结果汇总")
    print("=" * 60)
    header = f"{'档位':<14} {'耗时(s)':<9} {'正文tok':<9} {'思考tok':<9} {'思考占比':<9} {'吞吐(tok/s)':<12}"
    print(header)
    print("-" * 60)
    for r in results:
        print(f"{r['label']:<14} {r['avg_elapsed']:<9.2f} "
              f"{r['avg_content_tokens']:<9.1f} {r['avg_reasoning_tokens']:<9.1f} "
              f"{r['reasoning_ratio']*100:<9.1f}% {r['throughput_tok_per_s']:<12.2f}")

    with open("thinking_compare_results.json", "w", encoding="utf-8") as f:
        json.dump(results, f, indent=2, ensure_ascii=False)
    print("\n汇总已保存到 thinking_compare_results.json")
    print(f"每次请求原始返回（含思考链 reasoning_content）已保存到 {results_dir}/")
    print("=" * 60)


if __name__ == "__main__":
    asyncio.run(main())
