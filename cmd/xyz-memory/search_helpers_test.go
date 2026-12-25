package main

func searchVaultDir(dir string, key [32]byte, query, sourceFilter string, limit int) (vaultSearchResult, error) {
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return vaultSearchResult{}, err
	}
	return snap.search(query, sourceFilter, limit), nil
}
