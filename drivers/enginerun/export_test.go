package enginerun

type Verdict = verdict

const (
	Stay    = stay
	Repoint = repoint
	Restart = restart
)

func NewWatch(current string) *watch { return &watch{current: current} }

func (w *watch) Restarted(address string) bool { return w.restarted(address) }

func (w *watch) Judge(address string, reachable bool) Verdict { return w.judge(address, reachable) }
