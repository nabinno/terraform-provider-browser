//go:build !unix

package lock

// flock is a no-op on platforms without flock (e.g. Windows): in-process
// locking still serializes one apply, but concurrent separate runs against the
// same session are not guarded there.
func flock(string) (func(), error) {
	return func() {}, nil
}
