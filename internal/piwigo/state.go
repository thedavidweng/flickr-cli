package piwigo

// ImportState represents the state of an import item.
type ImportState string

const (
	StateSkippedExist ImportState = "skipped_existing"
	StateGeoDone      ImportState = "geo_done"
	StateDone         ImportState = "done"
	StateFailed       ImportState = "failed"
)
