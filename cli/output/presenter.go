package output

// d~start(+opres, :output_impl.presenter_interface)
// Presenter is implemented by each output mode (Plain, Color, JSON). Each method
// receives a typed Result and returns the rendered string. Presenters are pure:
// no I/O, no state mutation, no command dispatch. The caller (cli.RunWithRender)
// selects the Presenter based on user flags and TTY detection, then invokes the
// matching method via Render.
type Presenter interface {
	Todo(TodoResult) string
	List(ListResult) string
	Show(ShowResult) string
	Coverage(CoverageResult) string
	DiffClosure(DiffClosureResult) string
	DiffAll(DiffAllResult) string
	ChangeSummary(ChangeSummaryResult) string
	Ok(OkResult) string
	Error(ErrorResult) string
	Text(TextResult) string
	Version(VersionResult) string
}

// Render dispatches a Result to the matching Presenter method.
func Render(p Presenter, r Result) string {
	switch v := r.(type) {
	case TodoResult:
		return p.Todo(v)
	case ListResult:
		return p.List(v)
	case ShowResult:
		return p.Show(v)
	case CoverageResult:
		return p.Coverage(v)
	case DiffClosureResult:
		return p.DiffClosure(v)
	case DiffAllResult:
		return p.DiffAll(v)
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
