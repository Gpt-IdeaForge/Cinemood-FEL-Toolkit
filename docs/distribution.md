# Distribution and component inventory

- Windows application: Go standard library and Windows system APIs; no external Go module dependencies (see go.mod). Build with Go 1.24 or the configured compatible CI toolchain.
- Embedded A33 DRAM helper and derived cache code: existing GPL-2.0-or-later notices retained; corresponding source and build scripts under firmware/dramtest and firmware/usbtest. GPL text: firmware/dramtest/COPYING.
- The release links its exact source commit and retains the native firmware build recipes. No third-party Android firmware, user SD images, or ADB private keys are packaged.
- USB VID/PID 1209:0001 and 1209:0002 are existing test identities; this release does not change them or assert an allocation for general product distribution. Review allocation before distributing outside the test project.
- A project-wide license and official USB ID assignment require the owner's decision. No new license is inferred from individual source notices.

