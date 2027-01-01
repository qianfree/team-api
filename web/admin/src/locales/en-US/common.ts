// Common entries: buttons, statuses and prompts reused across pages
export default {
	action: {
		confirm: 'Confirm',
		cancel: 'Cancel',
	},
	tableSettings: {
		title: 'Table settings',
		reset: 'Reset',
		density: 'Density',
		densityMini: 'Compact',
		densitySmall: 'Small',
		densityMedium: 'Default',
		densityLarge: 'Loose',
		resizable: 'Resizable columns',
		columns: 'Columns & order',
		dragHint: 'Drag to reorder',
		pinLeft: 'Pin to left',
		unpinLeft: 'Unpin from left',
		pinRight: 'Pin to right',
		unpinRight: 'Unpin from right',
		moveUp: 'Move up',
		moveDown: 'Move down',
	},
	table: {
		totalPrefix: 'Total',
		totalSuffix: 'records',
		empty: 'No data',
	},
	request: {
		authExpired: 'Your session has expired. Sign in again',
		failed: 'Request failed',
		timeout: 'Request timed out. Try again later',
		network: 'Network error. Check that the backend service is reachable',
		serverFailed: 'Server request failed ({status})',
	},
	language: {
		switch: 'Switch language',
		followBrowser: 'Follow browser',
		confirmSwitch: 'Switching the language reloads the page. Unsaved changes will be lost.',
	},
}
