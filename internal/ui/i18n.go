package ui

// localize uses Chinese for both the default configuration and zero-value models.
func localize(language, zh, en string) string {
	if language == "en" {
		return en
	}
	return zh
}

func (a *App) tr(zh, en string) string {
	language := ""
	if a.cfg != nil {
		language = a.cfg.Language
	}
	return localize(language, zh, en)
}
