import { apiBaseUrl } from '../env'
import { L } from '../L'

/** 快速入门 / 代码示例片段。示例中的地址取当前站点真实域名，复制即用 */

export type CodeTab = 'curl' | 'python' | 'node' | 'go'

export const CODE_TABS: CodeTab[] = ['curl', 'python', 'node', 'go']

export const tabLabels: Record<CodeTab, string> = {
	curl: 'cURL',
	python: 'Python',
	node: 'Node.js',
	go: 'Go',
}

const curlExample = `curl -X POST ${apiBaseUrl}/v1/chat/completions \\
  -H "Authorization: Bearer sk-your-api-key" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "gpt-4o",
    "messages": [
      {"role": "system", "content": "You are a helpful assistant."},
      {"role": "user", "content": "Hello, world!"}
    ],
    "stream": true
  }'`

const pythonExample = `import openai

client = openai.OpenAI(
    api_key="sk-your-api-key",
    base_url="${apiBaseUrl}/v1"
)

response = client.chat.completions.create(
    model="gpt-4o",
    messages=[
        {"role": "system", "content": "You are a helpful assistant."},
        {"role": "user", "content": "Hello, world!"}
    ],
    stream=True
)

for chunk in response:
    print(chunk.choices[0].delta.content or "", end="")`

const nodeExample = `import OpenAI from "openai";

const client = new OpenAI({
  apiKey: "sk-your-api-key",
  baseURL: "${apiBaseUrl}/v1",
});

const stream = await client.chat.completions.create({
  model: "gpt-4o",
  messages: [
    { role: "system", content: "You are a helpful assistant." },
    { role: "user", content: "Hello, world!" },
  ],
  stream: true,
});

for await (const chunk of stream) {
  process.stdout.write(chunk.choices[0]?.delta?.content || "");
}`

const goExample = `package main

import (
    "context"
    "fmt"
    "io"

    "github.com/sashabaranov/go-openai"
)

func main() {
    config := openai.DefaultConfig("sk-your-api-key")
    config.BaseURL = "${apiBaseUrl}/v1"

    client := openai.NewClientWithConfig(config)

    stream, _ := client.CreateChatCompletionStream(context.Background(),
        openai.ChatCompletionRequest{
            Model: openai.GPT4o,
            Messages: []openai.ChatCompletionMessage{
                {Role: openai.ChatMessageRoleSystem, Content: "You are a helpful assistant."},
                {Role: openai.ChatMessageRoleUser, Content: "Hello, world!"},
            },
        },
    )
    defer stream.Close()

    for {
        resp, err := stream.Recv()
        if err == io.EOF {
            break
        }
        fmt.Print(resp.Choices[0].Delta.Content)
    }
}`

export const quickStartExamples: Record<CodeTab, string> = {
	curl: curlExample,
	python: pythonExample,
	node: nodeExample,
	go: goExample,
}

// ============================================================
// 代码示例章节的扩展片段（快速入门四种语言之外的场景）
// ============================================================
const embeddingExamplePython = `import openai

client = openai.OpenAI(
    api_key="sk-your-api-key",
    base_url="${apiBaseUrl}/v1"
)

response = client.embeddings.create(
    model="text-embedding-3-small",
    input="The quick brown fox jumps over the lazy dog"
)

print(response.data[0].embedding[:5])  # [0.0023, -0.0094, 0.0151, ...]`

const ttsExampleCurl = `curl -X POST ${apiBaseUrl}/v1/audio/speech \\
  -H "Authorization: Bearer sk-your-api-key" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "tts-1",
    "input": "Hello, welcome to Team API!",
    "voice": "alloy"
  }' \\
  --output speech.mp3`

const imageExamplePython = `import base64
from pathlib import Path

import openai

client = openai.OpenAI(
    api_key="sk-your-api-key",
    base_url="${apiBaseUrl}/v1",
)

# ${L('走 OpenAI 协议同步端点 /v1/images/generations（与 Playground 图片页一致）。', 'Uses the OpenAI-protocol sync endpoint /v1/images/generations (same as the Playground image tab).')}
# ${L('Gemini 系生图模型：quality 传原生档位，响应为 b64_json（content_type 标注实际格式）', 'Gemini image models: pass a native tier via quality; the response is b64_json (content_type marks the actual format)')}
result = client.images.generate(
    model="gemini-nano-banana-3",
    prompt="${L('一只戴墨镜的暹罗猫，电影感光效', 'A siamese cat wearing sunglasses, cinematic lighting')}",
    quality="2K",  # ${L('档位：256 / 512 / 1K / 2K / 4K / 8K；dall-e 系用 standard / hd', 'tiers: 256 / 512 / 1K / 2K / 4K / 8K; dall-e uses standard / hd')}
    # background="transparent",  # ${L('可选：透明抠图，输出 4 通道 RGBA PNG', 'optional: transparent cutout, outputs a 4-channel RGBA PNG')}
)

for i, item in enumerate(result.data):
    if item.b64_json:
        Path(f"cat-{i}.png").write_bytes(base64.b64decode(item.b64_json))
    elif item.url:  # ${L('dall-e 等渠道可能直接返回下载链接', 'dall-e style channels may return a download link directly')}
        print(f"cat-{i}: {item.url}")`

const rerankExamplePython = `import requests

resp = requests.post(
    "${apiBaseUrl}/v1/rerank",
    headers={
        "Authorization": "Bearer sk-your-api-key",
        "Content-Type": "application/json"
    },
    json={
        "model": "jina-reranker-v2-base-multilingual",
        "query": "What is quantum computing?",
        "documents": [
            "Quantum computing uses quantum mechanics...",
            "Machine learning is a branch of AI...",
            "Quantum bits are the basic unit of quantum computing..."
        ],
        "top_n": 3
    }
)

for result in resp.json()["results"]:
    print(f"#{result['index']} score={result['relevance_score']:.2f}")`

const streamChatExampleNode = `import OpenAI from "openai";

const client = new OpenAI({
  apiKey: "sk-your-api-key",
  baseURL: "${apiBaseUrl}/v1",
});

// Streaming chat with tool calling
const stream = await client.chat.completions.create({
  model: "gpt-4o",
  messages: [
    { role: "system", content: "You are a weather assistant." },
    { role: "user", content: "What's the weather in Beijing?" },
  ],
  tools: [{
    type: "function",
    function: {
      name: "get_weather",
      description: "Get current weather for a location",
      parameters: {
        type: "object",
        properties: {
          location: { type: "string", description: "City name" }
        },
        required: ["location"]
      }
    }
  }],
  stream: true,
});

for await (const chunk of stream) {
  const delta = chunk.choices[0]?.delta;
  if (delta?.content) process.stdout.write(delta.content);
  if (delta?.tool_calls) {
    for (const tc of delta.tool_calls) {
      console.log("Tool call:", tc.function?.name, tc.function?.arguments);
    }
  }
}`

const claudeExamplePython = `from anthropic import Anthropic

# ${L('Anthropic SDK 会在 base_url 后自动拼接 /v1/messages，', 'The Anthropic SDK appends /v1/messages to base_url automatically,')}
# ${L('因此这里填站点根地址（不要带 /v1 后缀）', 'so put the site root address here (no /v1 suffix)')}
client = Anthropic(
    api_key="sk-your-api-key",
    base_url="${apiBaseUrl}"
)

message = client.messages.create(
    model="claude-sonnet-4-20250514",
    max_tokens=1024,
    messages=[
        {"role": "user", "content": "Explain quantum entanglement."}
    ]
)

print(message.content[0].text)`

const geminiExamplePython = `from google import genai
from google.genai.types import HttpOptions

# ${L('Gemini 原生 SDK：base_url 指向站点根地址，接口路径带 /v1beta 前缀', 'Native Gemini SDK: base_url points to the site root; API paths carry the /v1beta prefix')}
client = genai.Client(
    api_key="sk-your-api-key",
    http_options=HttpOptions(base_url="${apiBaseUrl}"),
)

response = client.models.generate_content(
    model="gemini-2.0-flash",
    contents="Explain quantum computing simply.",
)

print(response.text)`

const videoExamplePython = `import time

import openai

client = openai.OpenAI(
    api_key="sk-your-api-key",
    base_url="${apiBaseUrl}/v1",
)

# ${L('OpenAI Videos 协议：提交后轮询直到 completed', 'OpenAI Videos protocol: submit, then poll until completed')}
video = client.videos.create(
    model="doubao-seedance-2-0-260128",
    prompt="${L('航拍镜头缓缓掠过云海之上的雪山日出，电影质感', 'Aerial shot slowly sweeping over a sunrise above snow mountains, cinematic look')}",
    seconds="5",
    size="720p",
    extra_body={
        "references": '[{"role": "first_frame", "url": "https://cdn.example.com/first-frame.png"}]',
    },
)

while True:
    video = client.videos.retrieve(video.id)
    if video.status == "completed":
        # ${L('video_url 为扩展字段：免认证的签名交付直链', 'video_url is an extension field: a signed delivery direct link requiring no auth')}
        print(video.video_url)
        break
    if video.status == "failed":
        raise RuntimeError(video.error)
    time.sleep(2)`

export interface CodeExample {
	title: string
	lang: string
	code: string
}

export const codeExamples: CodeExample[] = [
	{ title: L('Python 流式聊天', 'Python streaming chat'), lang: 'python', code: pythonExample },
	{ title: L('Node.js 流式调用', 'Node.js streaming call'), lang: 'javascript', code: nodeExample },
	{ title: L('Go 流式调用', 'Go streaming call'), lang: 'go', code: goExample },
	{ title: L('Python 向量嵌入', 'Python embeddings'), lang: 'python', code: embeddingExamplePython },
	{ title: L('cURL 语音合成', 'cURL speech synthesis'), lang: 'bash', code: ttsExampleCurl },
	{ title: L('Python 图像生成', 'Python image generation'), lang: 'python', code: imageExamplePython },
	{ title: L('Python 文档重排序', 'Python document rerank'), lang: 'python', code: rerankExamplePython },
	{ title: L('Node.js 工具调用流式', 'Node.js streaming with tool calls'), lang: 'javascript', code: streamChatExampleNode },
	{ title: L('Python Claude API 调用', 'Python Claude API call'), lang: 'python', code: claudeExamplePython },
	{ title: L('Python Gemini API 调用', 'Python Gemini API call'), lang: 'python', code: geminiExamplePython },
	{ title: L('Python 视频生成与轮询', 'Python video generation with polling'), lang: 'python', code: videoExamplePython },
]
