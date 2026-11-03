package orch

// Project workspaces are shared between the control plane and the daemon, which
// may run as different users in a common group (see deploy/prod). Directories and
// files are therefore group-writable; the process umask (0002 in production)
// still decides the final bits. The .shipyard directory (secrets.env) is created
// separately as 0750/0640: readable by the group, never writable by it.
const (
	workspaceDirMode  = 0o775
	workspaceFileMode = 0o664
)
