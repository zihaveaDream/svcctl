package ui

const helpText = `svcctl keys

Modes:
  NORMAL    safe browsing mode; service control keys are inactive
  f         enter JUMP mode
  c         enter CONTROL mode
  esc / q   leave the current key mode

Navigation:
  j / ↓     next service
  k / ↑     prev service
  q / ^C    quit

JUMP mode:
  A-Z       jump to the next visible service with that initial
  n         sort by service name; press again to reverse
  p         sort by PID; press again to reverse
  enter     switch to CONTROL mode

CONTROL mode:
  S         start
  s         stop / close running process
  a         enable launchd item
  d         disable launchd item
  D         disable and stop
  R         restore last saved state for this service
  r         restart

Inspect:
  l         fullscreen logs (f: toggle stdout/stderr; q/esc: back)
  p         refresh port probe (lsof)
  t         curl test through configured proxy
  P         power / sleep assertion diagnosis

Edit:
  e         edit service config (e.g. helen.yaml)
  E         edit svcctl config.toml

Other:
  H         toggle showing unregistered services
  ?         this help
`

func (a *App) renderHelp() string {
	return a.renderFrame(helpText + "\n[any key] back")
}
