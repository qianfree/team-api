package common

import (
	"encoding/json"
	"testing"

	"github.com/qianfree/team-api/relay/constant"
)

func mustRawMap(t *testing.T, body string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("unmarshal test body: %v", err)
	}
	return m
}

func TestExtractRelayRequestMeta(t *testing.T) {
	tests := []struct {
		name string
		mode constant.RelayMode
		body string
		want *RequestMeta
	}{
		{
			name: "openai images generation basic",
			mode: constant.RelayModeImagesGenerations,
			body: `{"model":"gpt-image-1","prompt":"a cat","size":"1536x1024","quality":"high","n":2}`,
			want: &RequestMeta{
				Size:    "1536x1024",
				Quality: "high",
				Count:   2,
			},
		},
		{
			name: "doubao 2K in size and reference image",
			mode: constant.RelayModeImagesGenerations,
			body: `{"model":"doubao-seedream-4","size":"2k","image":"https://example.com/a.png"}`,
			want: &RequestMeta{
				Resolution:  "2K",
				Count:       1,
				HasRefImage: true,
			},
		},
		{
			name: "gemini compat 4K overloaded in quality",
			mode: constant.RelayModeImagesGenerations,
			body: `{"model":"gemini-3-pro-image","size":"16:9","quality":"4K"}`,
			want: &RequestMeta{
				Resolution:  "4K",
				AspectRatio: "16:9",
				Count:       1,
			},
		},
		{
			name: "openai images edits multipart fields",
			mode: constant.RelayModeImagesEdits,
			body: `{"model":"gpt-image-1","size":"1024*1024","quality":"low","n":"3"}`,
			want: &RequestMeta{
				Size:        "1024x1024",
				Quality:     "low",
				Count:       3,
				HasRefImage: true,
			},
		},
		{
			name: "gemini native imageConfig with ref image",
			mode: constant.RelayModeGeminiChat,
			body: `{"contents":[{"parts":[{"text":"edit"},{"inlineData":{"mimeType":"image/png","data":"abc"}}]}],"generationConfig":{"imageConfig":{"imageSize":"2K","aspectRatio":"3:2"}}}`,
			want: &RequestMeta{
				Resolution:  "2K",
				AspectRatio: "3:2",
				HasRefImage: true,
			},
		},
		{
			name: "gemini normal vision chat ignored",
			mode: constant.RelayModeGeminiChat,
			body: `{"contents":[{"parts":[{"text":"what is this"},{"inlineData":{"mimeType":"image/png","data":"abc"}}]}]}`,
			want: nil,
		},
		{
			name: "openai chat with image_config and input image",
			mode: constant.RelayModeChatCompletions,
			body: `{"model":"gemini-3-pro-image","image_config":{"image_size":"4K","aspect_ratio":"1:1"},"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://a"}}]}]}`,
			want: &RequestMeta{
				Resolution:  "4K",
				AspectRatio: "1:1",
				HasRefImage: true,
			},
		},
		{
			name: "openai chat normal text returns nil",
			mode: constant.RelayModeChatCompletions,
			body: `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`,
			want: nil,
		},
		{
			name: "openai responses image_generation tool",
			mode: constant.RelayModeResponses,
			body: `{"model":"gpt-4.1","tools":[{"type":"image_generation","size":"1024x1024","quality":"medium"}],"input":[{"role":"user","content":[{"type":"input_image","image_url":"https://a"}]}]}`,
			want: &RequestMeta{
				Size:        "1024x1024",
				Quality:     "medium",
				HasRefImage: true,
			},
		},
		{
			name: "images output_format with transparent background",
			mode: constant.RelayModeImagesGenerations,
			body: `{"model":"gpt-image-1","prompt":"logo","output_format":"PNG","background":"transparent"}`,
			want: &RequestMeta{
				Format:      "png",
				Transparent: true,
				Count:       1,
			},
		},
		{
			name: "images jpg alias and opaque background ignored",
			mode: constant.RelayModeImagesGenerations,
			body: `{"model":"gpt-image-1","output_format":"JPG","background":"opaque"}`,
			want: &RequestMeta{
				Format: "jpeg",
				Count:  1,
			},
		},
		{
			name: "response_format is transport encoding not collected",
			mode: constant.RelayModeImagesGenerations,
			body: `{"model":"dall-e-3","response_format":"b64_json"}`,
			want: &RequestMeta{Count: 1},
		},
		{
			name: "generic format fallback when output_format absent",
			mode: constant.RelayModeImagesEdits,
			body: `{"model":"x","format":"WebP"}`,
			want: &RequestMeta{
				Format:      "webp",
				Count:       1,
				HasRefImage: true,
			},
		},
		{
			name: "responses tool output_format and transparent",
			mode: constant.RelayModeResponses,
			body: `{"model":"gpt-4.1","tools":[{"type":"image_generation","output_format":"webp","background":"transparent"}]}`,
			want: &RequestMeta{
				Format:      "webp",
				Transparent: true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ExtractRelayRequestMeta(tc.mode, mustRawMap(t, tc.body))
			if tc.want == nil {
				if got != nil {
					t.Fatalf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("expected %+v, got nil", tc.want)
			}
			if *got != *tc.want {
				t.Fatalf("got %+v, want %+v", *got, *tc.want)
			}
		})
	}
}

func TestExtractTaskRequestMeta(t *testing.T) {
	t.Run("normalized openai videos with metadata size and duration and references", func(t *testing.T) {
		body := []byte(`{
			"model":"sora-2",
			"seconds":"8",
			"ratio":"16:9",
			"references":[
				{"role":"first_frame","url":"https://a.png"},
				{"role":"reference_video","url":"https://b.mp4","duration":5}
			],
			"metadata":{"size":"1280x720","duration":8,"mode":"pro"}
		}`)
		got := ExtractTaskRequestMeta(constant.RelayModeVideos, body, nil)
		want := RequestMeta{
			Size:        "1280x720",
			AspectRatio: "16:9",
			Quality:     "pro",
			Duration:    8,
			HasRefImage: true,
			HasRefVideo: true,
		}
		if got == nil || *got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("video_generations with resolution and negative auto duration fallback to ratios", func(t *testing.T) {
		body := []byte(`{"model":"wan2.6","duration":-1,"resolution":"1080p","aspect_ratio":"9:16"}`)
		ratios := map[string]any{
			"spec.duration":          float64(10),
			"spec.resolution":        "1080P",
			"spec.input_image_count": float64(2),
		}
		got := ExtractTaskRequestMeta(constant.RelayModeVideoGenerations, body, ratios)
		want := RequestMeta{
			Resolution:  "1080P",
			AspectRatio: "9:16",
			Duration:    10,
			HasRefImage: true,
		}
		if got == nil || *got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("sync image async with default count", func(t *testing.T) {
		body := []byte(`{"model":"qwen-image-2.0","size":"1024*1024","images":["https://a.png"]}`)
		got := ExtractTaskRequestMeta(constant.RelayModeImagesGenerations, body, nil)
		want := RequestMeta{
			Size:        "1024x1024",
			Count:       1,
			HasRefImage: true,
		}
		if got == nil || *got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("async image body format and transparent background", func(t *testing.T) {
		body := []byte(`{"model":"x","parameters":{"output_format":"jpg","transparent_background":true}}`)
		got := ExtractTaskRequestMeta(constant.RelayModeImagesGenerations, body, nil)
		want := RequestMeta{
			Format:      "jpeg",
			Transparent: true,
			Count:       1,
		}
		if got == nil || *got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

func TestMergeRequestMetaMaterialUsage(t *testing.T) {
	base := &RequestMeta{
		Resolution:  "720P",
		Duration:    5,
		AspectRatio: "16:9",
	}
	merged, changed := MergeRequestMetaMaterialUsage(base, &TaskMaterialUsage{
		Resolution:        "1080p",
		OutputSeconds:     8,
		InputImageCount:   1,
		InputVideoSeconds: 4,
	})
	if !changed {
		t.Fatalf("expected changed=true")
	}
	want := RequestMeta{
		Resolution:  "1080P",
		Duration:    8,
		AspectRatio: "16:9",
		HasRefImage: true,
		HasRefVideo: true,
	}
	if merged == nil || *merged != want {
		t.Fatalf("got %+v, want %+v", merged, want)
	}
	// Original should not be mutated
	if base.Resolution != "720P" || base.Duration != 5 {
		t.Fatalf("base mutated: %+v", base)
	}
}
