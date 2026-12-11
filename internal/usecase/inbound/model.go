package inbound

// Detail texts stored on finished inbox items; operators read them in the inbox table.
const (
	detailStale           = "stale or replayed change: an equal or newer version was already applied"
	detailUnknownParent   = "deal's parent record is not linked to any organization"
	detailNotLinked       = "marketing record is not linked to any organization yet"
	detailPoison          = "gave up after too many attempts (poison message)"
	detailUnsupportedKind = "change kind not handled by this slice"
)
