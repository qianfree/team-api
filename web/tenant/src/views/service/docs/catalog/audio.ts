import type { Category } from '../types'

/** 语音接口（TTS / STT / 翻译） */
export const audioCategory: Category = {
	id: 'audio',
	label: '语音接口',
	icon: 'musicalNote',
	endpoints: [
		{
			id: 'audio-speech',
			method: 'POST',
			path: '/v1/audio/speech',
			title: '文本转语音',
			desc: '文本转语音。将文本转换为自然语音音频，支持多种声音和输出格式。兼容 OpenAI Audio Speech API，成功响应为音频二进制流。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID（如 tts-1）', required: true },
				{ field: 'input', type: 'string', desc: '要转换的文本内容', required: true },
				{ field: 'voice', type: 'string', desc: '声音类型（alloy / echo / fable / onyx / nova / shimmer）', required: true },
				{ field: 'response_format', type: 'string', desc: '输出格式（mp3 / opus / aac / flac / wav / pcm）' },
				{ field: 'speed', type: 'number', desc: '语速（0.25-4.0，默认 1.0）' },
				{ field: 'instructions', type: 'string', desc: '语音生成指令（如语气、情感描述）' },
			],
			example: {
				req: `{
  "model": "tts-1",
  "input": "The quick brown fox jumps over the lazy dog.",
  "voice": "alloy",
  "response_format": "mp3",
  "speed": 1.0
}`,
			},
		},
		{
			id: 'audio-transcriptions',
			method: 'POST',
			path: '/v1/audio/transcriptions',
			title: '语音转文字',
			desc: '语音转文本（转录）。将音频文件转录为文字，支持多种音频格式和语言。兼容 OpenAI Audio Transcriptions API（multipart/form-data 上传）。',
			params: [
				{ field: 'file', type: 'file', desc: '音频文件（mp3/mp4/wav/m4a/webm 等）', required: true },
				{ field: 'model', type: 'string', desc: '模型 ID（如 whisper-1）', required: true },
				{ field: 'language', type: 'string', desc: '音频语言（ISO 639-1 如 zh、en）' },
				{ field: 'prompt', type: 'string', desc: '转录提示词（帮助识别专有名词等）' },
				{ field: 'response_format', type: 'string', desc: '输出格式（json / text / srt / vtt）' },
				{ field: 'timestamp_granularities', type: 'array', desc: '时间戳粒度（word / segment）' },
			],
			example: {
				req: `// multipart/form-data 上传
// file: <audio file binary>
{
  "model": "whisper-1",
  "language": "zh",
  "response_format": "json"
}`,
				resp: `{
  "text": "这是一段语音转文字的测试音频。"
}`,
			},
		},
		{
			id: 'audio-translations',
			method: 'POST',
			path: '/v1/audio/translations',
			title: '音频翻译',
			desc: '音频翻译。将任意语言的音频翻译为英文文本。兼容 OpenAI Audio Translations API（multipart/form-data 上传）。',
			params: [
				{ field: 'file', type: 'file', desc: '音频文件', required: true },
				{ field: 'model', type: 'string', desc: '模型 ID（如 whisper-1）', required: true },
				{ field: 'prompt', type: 'string', desc: '翻译提示词' },
				{ field: 'response_format', type: 'string', desc: '输出格式（json / text / srt / vtt）' },
			],
			example: {
				req: `// multipart/form-data 上传
// file: <audio file binary>
{
  "model": "whisper-1",
  "response_format": "json"
}`,
				resp: `{
  "text": "This is a test audio for translation."
}`,
			},
		},
	],
}
