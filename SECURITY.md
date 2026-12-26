# Security

DeskSafe works on personal files on the PC and never connects to the internet. Its security model
is described in [docs/SPEC-gui.md](docs/SPEC-gui.md) (section 4).

## Reporting a vulnerability

Please report suspected vulnerabilities privately through GitHub's
"Report a vulnerability" (Security tab of this repository), not in a public issue.
Include the version (in the properties of `DeskSafe.exe`), the affected part and steps to reproduce.

## Scope

- In scope: `DeskSafe.exe` with its WebAssembly modules, the release files.
- Out of scope: Windows, and other programs that open the files. A fault in Ghostscript, libde265, libFLAC
  or mpg123 itself belongs to that project, but please tell us too if it affects DeskSafe.

Never attach real documents, photos or exports of a password manager to a report.
