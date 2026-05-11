package ui

const helpText = `svcctl keys

Navigation:
  j / ↓     next service
  k / ↑     prev service
  q / ^C    quit

Service control:
  S         start
  s         stop
  r         restart

Inspect:
  l         fullscreen logs (f: toggle stdout/stderr; q/esc: back)
  p         refresh port probe (lsof)
  t         curl test through configured proxy

Edit:
  e         edit service config (e.g. helen.yaml)
  E         edit svcctl config.toml

Other:
  H         toggle showing unregistered services
  ?         this help
`

func (a *App) renderHelp() string {
	return styleApp.Render(helpText + "\n[any key] back")
}
