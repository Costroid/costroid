package store

// AttestingRunLock is the lock an attestation takes on its attesting run, so
// a test can hold it from a transaction of its own.
func AttestingRunLock(tenant TenantID, repository, run string) int64 {
	return attestingRunLock(tenant, repository, run)
}
