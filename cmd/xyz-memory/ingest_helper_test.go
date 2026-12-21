package main

// ingestRecordsToDir is the batch path (import-dir, Studio file drop,
// import-folder) as the tests call it: a forgotten ID is never brought back.
func ingestRecordsToDir(dir string, key [32]byte, incoming []record, perVol int) (added, skipped, written int, err error) {
	res, err := ingestRecords(dir, key, incoming, perVol, false)
	return res.Added, res.Skipped, res.Written, err
}
