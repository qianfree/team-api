import type { Category } from '../types'
import { L } from '../L'

/** 语音接口（TTS / STT / 翻译） */
export const audioCategory: Category = {
	id: 'audio',
	label: L('语音接口', 'Audio'),
	icon: 'musicalNote',
	endpoints: [
		{
			id: 'audio-speech',
			method: 'POST',
			path: '/v1/audio/speech',
			title: L('文本转语音', 'Text to speech'),
			desc: L('文本转语音。将文本转换为自然语音音频，支持多种声音和输出格式。兼容 OpenAI Audio Speech API，成功响应为音频二进制流。', 'Text to speech. Converts text into natural speech audio with multiple voices and output formats. Compatible with the OpenAI Audio Speech API; a successful response is the raw audio binary stream.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID（如 tts-1）', 'Model ID (e.g. tts-1)'), required: true },
				{ field: 'input', type: 'string', desc: L('要转换的文本内容', 'Text to convert'), required: true },
				{ field: 'voice', type: 'string', desc: L('声音类型（alloy / echo / fable / onyx / nova / shimmer）', 'Voice (alloy / echo / fable / onyx / nova / shimmer)'), required: true },
				{ field: 'response_format', type: 'string', desc: L('输出格式（mp3 / opus / aac / flac / wav / pcm）', 'Output format (mp3 / opus / aac / flac / wav / pcm)') },
				{ field: 'speed', type: 'number', desc: L('语速（0.25-4.0，默认 1.0）', 'Speed (0.25-4.0, default 1.0)') },
				{ field: 'instructions', type: 'string', desc: L('语音生成指令（如语气、情感描述）', 'Speech generation instructions (tone, emotion, etc.)') },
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
			title: L('语音转文字', 'Transcribe speech'),
			desc: L('语音转文本（转录）。将音频文件转录为文字，支持多种音频格式和语言。兼容 OpenAI Audio Transcriptions API（multipart/form-data 上传）。', 'Speech to text (transcription). Transcribes an audio file into text, supporting many audio formats and languages. Compatible with the OpenAI Audio Transcriptions API (multipart/form-data upload).'),
			params: [
				{ field: 'file', type: 'file', desc: L('音频文件（mp3/mp4/wav/m4a/webm 等）', 'Audio file (mp3/mp4/wav/m4a/webm, etc.)'), required: true },
				{ field: 'model', type: 'string', desc: L('模型 ID（如 whisper-1）', 'Model ID (e.g. whisper-1)'), required: true },
				{ field: 'language', type: 'string', desc: L('音频语言（ISO 639-1 如 zh、en）', 'Audio language (ISO 639-1, e.g. zh, en)') },
				{ field: 'prompt', type: 'string', desc: L('转录提示词（帮助识别专有名词等）', 'Transcription prompt (helps recognize proper nouns, etc.)') },
				{ field: 'response_format', type: 'string', desc: L('输出格式（json / text / srt / vtt）', 'Output format (json / text / srt / vtt)') },
				{ field: 'timestamp_granularities', type: 'array', desc: L('时间戳粒度（word / segment）', 'Timestamp granularity (word / segment)') },
			],
			example: {
				req: `// ${L('multipart/form-data 上传', 'multipart/form-data upload')}
// file: <audio file binary>
{
  "model": "whisper-1",
  "language": "zh",
  "response_format": "json"
}`,
				resp: `{
  "text": "${L('这是一段语音转文字的测试音频。', 'This is a test audio for speech-to-text.')}"
}`,
			},
		},
		{
			id: 'audio-translations',
			method: 'POST',
			path: '/v1/audio/translations',
			title: L('音频翻译', 'Translate audio'),
			desc: L('音频翻译。将任意语言的音频翻译为英文文本。兼容 OpenAI Audio Translations API（multipart/form-data 上传）。', 'Audio translation. Translates audio in any language into English text. Compatible with the OpenAI Audio Translations API (multipart/form-data upload).'),
			params: [
				{ field: 'file', type: 'file', desc: L('音频文件', 'Audio file'), required: true },
				{ field: 'model', type: 'string', desc: L('模型 ID（如 whisper-1）', 'Model ID (e.g. whisper-1)'), required: true },
				{ field: 'prompt', type: 'string', desc: L('翻译提示词', 'Translation prompt') },
				{ field: 'response_format', type: 'string', desc: L('输出格式（json / text / srt / vtt）', 'Output format (json / text / srt / vtt)') },
			],
			example: {
				req: `// ${L('multipart/form-data 上传', 'multipart/form-data upload')}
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
