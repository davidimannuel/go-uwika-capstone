package app

import "html/template"

func icon(name string) template.HTML {
	paths := map[string]string{
		"home":   `<path d="m3 10 9-7 9 7v10a1 1 0 0 1-1 1h-5v-7H9v7H4a1 1 0 0 1-1-1Z"/>`,
		"guide":  `<path d="M12 5v16M3 3h5a4 4 0 0 1 4 4 4 4 0 0 1 4-4h5v16h-5a4 4 0 0 0-4 2 4 4 0 0 0-4-2H3V3Z"/>`,
		"sale":   `<path d="M6 3h12v18l-3-2-3 2-3-2-3 2V3Z"/><path d="M9 8h6M9 12h6M9 16h3"/>`,
		"stock":  `<path d="m12 3 9 5-9 5-9-5 9-5ZM3 8v9l9 5 9-5V8M12 13v9M7.5 5.5l9 5"/>`,
		"chart":  `<path d="M4 3v17h17M8 15v-4m5 4V7m5 8V4"/>`,
		"plus":   `<path d="M12 5v14M5 12h14"/>`,
		"arrow":  `<path d="M5 12h14m-5-5 5 5-5 5"/>`,
		"back":   `<path d="M19 12H5m5-5-5 5 5 5"/>`,
		"search": `<circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 5 5"/>`,
		"leaf":   `<path d="M20 4c0 12-4 16-10 16a6 6 0 0 1-6-6C4 8 10 4 20 4ZM4 20 15 9"/>`,
		"users":  `<circle cx="9" cy="7" r="3"/><path d="M3 21v-3a6 6 0 0 1 12 0v3M16 4a3 3 0 0 1 0 6m2 5a5 5 0 0 1 3 5"/>`,
		"logout": `<path d="M9 4H4v16h5m5-13 5 5-5 5m-6-5h11"/>`,
		"down":   `<path d="M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5"/>`,
		"in":     `<path d="M12 3v12m-5-5 5 5 5-5M4 14v7h16v-7"/>`,
		"cook":   `<path d="M4 11h16v3a8 8 0 0 1-16 0v-3Zm2 10h12M8 7V3m4 4V2m4 5V3"/>`,
		"out":    `<path d="M12 15V3m-5 5 5-5 5 5M4 14v7h16v-7"/>`,
		"check":  `<path d="m5 12 4 4L20 5M20 13v7H3V3h12"/>`,
		"alert":  `<path d="m12 3 10 18H2L12 3Zm0 6v5m0 3h.01"/>`,
		"menu":   `<path d="M4 6h16M4 12h16M4 18h16"/>`,
		"close":  `<path d="m6 6 12 12M6 18 18 6"/>`,
		"edit":   `<path d="m16 3 5 5-12 12-6 1 1-6L16 3Zm-3 3 5 5"/>`,
		"lock":   `<rect x="4" y="10" width="16" height="11" rx="2"/><path d="M8 10V6a4 4 0 0 1 8 0v4m-4 5v2"/>`,
		"test":   `<path d="M9 3h6m-5 0v6l-6 10a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2L14 9V3M7 15h10"/>`,
		"wallet": `<path d="M20 8V5a2 2 0 0 0-2-2H5a3 3 0 0 0 0 6h15v12H5a3 3 0 0 1-3-3V6m18 6h-5v5h5m-4-2.5h.01"/>`,
	}
	p, ok := paths[name]
	if !ok {
		p = paths["stock"]
	}
	return template.HTML(`<svg class="icon" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` + p + `</svg>`)
}
