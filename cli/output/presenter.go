package output

// d~start(+opres, :output_impl.presenter_interface)
// Presenter is implemented by each output mode (Plain, Color, JSON). Each method
// receives a typed Result and returns the rendered string. Presenters are pure:
// no I/O, no state mutation, no command dispatch. The caller (cli.RunWithRender)
// selects the Presenter based on user flags and TTY detection, then invokes the
// matching method via Render.
type Presenter interface {
	Status(StatusResult) string
	Check(CheckResult) string
	Inspect(InspectResult) string
	Tree(TreeResult) string
	Complete(CompleteResult) string
	Coverage(CoverageResult) string
	ChangeSummary(ChangeSummaryResult) string
	Ok(OkResult) string
	Error(ErrorResult) string
	Text(TextResult) string
	Version(VersionResult) string
}

// Render dispatches a Result to the matching Presenter method.
func Render(p Presenter, r Result) string {
	switch v := r.(type) {
	case StatusResult:
		return p.Status(v)
	case CheckResult:
		return p.Check(v)
	case InspectResult:
		return p.Inspect(v)
	case TreeResult:
		return p.Tree(v)
	case CompleteResult:
		return p.Complete(v)
	case CoverageResult:
		return p.Coverage(v)
	case ChangeSummaryResult:
		return p.ChangeSummary(v)
	case OkResult:
		return p.Ok(v)
	case ErrorResult:
		return p.Error(v)
	case TextResult:
		return p.Text(v)
	case VersionResult:
		return p.Version(v)
	default:
		return ""
	}
}

// d~end(+opres)
