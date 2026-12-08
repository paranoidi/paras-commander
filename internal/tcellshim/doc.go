// Package tcellshim holds the few helpers that wrap tcell APIs whose shape changes in tcell v3
// (event posting, key-event runes, style decomposition). Wake and Post are the only production
// posting entry points. Production code calls these instead of the tcell methods, so the v3
// switch changes only this package. It imports nothing from this module.
package tcellshim
