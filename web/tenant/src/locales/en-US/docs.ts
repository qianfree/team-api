// docs module entries: API docs page UI strings (catalog/*.ts data files use the local
// bilingual helper L() instead of this dictionary)
export default {
	// Shared: copy button states
	common: {
		copy: 'Copy',
		copied: 'Copied',
	},
	// Page shell (DocsPage.vue)
	page: {
		title: 'API Docs',
		here: 'Current location',
		toc: 'Contents',
		testOnline: 'Try online',
		fallback: 'Docs',
	},
	// Contents tree (DocsNav.vue)
	nav: {
		searchPlaceholder: 'Search endpoints or paths',
		searchAria: 'Search endpoints',
		clearSearchAria: 'Clear search',
		tocAria: 'Docs contents',
		navAria: 'Docs contents',
		label: 'Docs',
		apiReference: 'API Reference',
		noMatch: 'No matching endpoints',
	},
	// Mobile drawer (DocsDrawer.vue)
	drawer: {
		aria: 'Docs contents',
		title: 'Docs contents',
		closeAria: 'Close contents',
	},
	// Quick start (QuickStartSection.vue)
	quickstart: {
		authMethod: 'Authentication',
		compatibleProtocols: 'Compatible protocols',
		step1Title: 'Get an API key',
		step1Sub: 'Keys can restrict models and rate limits; never commit them to version control',
		manageKeys: 'Manage keys',
		step1BodyPrefix: 'Create a new key on the ',
		step1BodyLink: 'API Keys',
		step1BodySuffix: ' page of the console. Each key can be restricted to specific models and configured with rate limits. Keep it safe — never share it or commit it to version control.',
		step2Title: 'Make your first request',
		step2Sub: 'Compatible with the OpenAI SDK; just replace base_url and the API key',
		step3Title: 'Explore and test',
		step3Sub: 'Multiple protocols are available in parallel; the model list follows the API response',
		step3BodyPrefix: 'Use the Playground to try different parameter combinations online, or query the full list of models available to the current key via the ',
		step3BodySuffix: ' endpoint.',
		openPlayground: 'Open Playground',
		viewApiReference: 'View API Reference',
		compatOpenai: 'OpenAI protocol',
		compatClaude: 'Claude protocol',
		compatGemini: 'Gemini protocol',
	},
	// API reference overview (ApiOverviewSection.vue)
	overview: {
		matchedPrefix: '',
		matchedSuffix: ' endpoints matched, {total} in total.',
		totalPrefix: '',
		totalSuffix: ' endpoints in total. Pick an endpoint from the contents on the left to view its parameters and examples; click any row for details.',
		empty: 'No endpoints or paths matching "{query}"',
		clearSearch: 'Clear search',
	},
	// Endpoint detail (EndpointDetail.vue)
	detail: {
		backToAll: 'All endpoints',
		colField: 'Field',
		colType: 'Type',
		colRequired: 'Required',
		colDesc: 'Description',
		required: 'Required',
		optional: 'Optional',
		copyPathAria: 'Copy path {path}',
		paramsTitle: 'Request parameters',
		authHintPrefix: 'All requests must carry the ',
		authHintSuffix: ' header',
		reqExamplesTabbed: 'Request examples (switch by scenario)',
		reqExample: 'Request example',
		respExample: 'Response example',
		footDebuggable: 'This endpoint can be debugged directly in the Playground',
		footReadonly: 'This endpoint is a read-only query or task operation; no extra configuration needed',
		testInPlayground: 'Test in Playground',
		pagerAria: 'Endpoint pagination',
		prev: 'Previous',
		next: 'Next',
	},
	// Code examples section (CodeExamplesSection.vue)
	examples: {
		introPrefix: 'Team API is compatible with the OpenAI / Anthropic / Gemini SDKs; just change ',
		introSuffix: ' to switch seamlessly. Code blocks can be copied and used directly.',
	},
	// Error codes section (ErrorCodesSection.vue)
	errors: {
		introPrefix: 'Relay endpoints (',
		introJoiner: ', ',
		introRelayNote: ') use the OpenAI-compatible error format; ',
		introClaudeNote: ' (Claude protocol) uses the native Claude format instead; management endpoints (',
		introSuffix: ') use the unified response format.',
		relayFormatTitle: 'OpenAI-compatible error format',
		relayFormatSub: 'For /v1/* and /v1beta/* endpoints; code / param are always null',
		claudeFormatTitle: 'Claude error format',
		claudeFormatSub: 'Only /v1/messages; type uses the official Claude vocabulary, with the x-should-retry header',
		mgmtFormatTitle: 'Management endpoint error format',
		mgmtFormatSub: 'For /api/* endpoints; business codes ≥ 10000 map to HTTP 422, success responses share the same structure (code is 0)',
		relayCodesTitle: 'Relay endpoint error codes',
		colStatus: 'HTTP status',
		colDesc: 'Description',
		colExample: 'Example message',
	},
}
