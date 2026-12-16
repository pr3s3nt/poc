// Package gitforeground keeps git from leaving detached processes behind.
//
// After fetch, clone or commit, git may start automatic maintenance (gc,
// commit-graph, prefetch) and by default detaches it into its own session.
// The detached process is reparented to PID 1 when its git parent exits. In
// a container where the orchestrator is PID 1, nothing reaps it and every
// command leaves a zombie until the container's PID limit is reached
// (issue #121). Running automatic maintenance in the foreground makes the
// git command wait for it, so Go's exec.Cmd reaps the whole tree.
package gitforeground

// Config returns the git command-line options ("-c" pairs) that keep
// automatic maintenance in the foreground. Put them before the subcommand.
func Config() []string {
	return []string{"-c", "maintenance.autoDetach=false", "-c", "gc.autoDetach=false"}
}
