package ownership

// KindLowDiskSpace is the disk with least free space, among those holding the
// harness's state directory, the repository and the harness's temporary
// folder, having less free than execution.disk_low_free_gib
// (docs/designs/low-disk-space.md, section 3). The disk, named by the folders
// it holds, is the ID. It is computed afresh by every reading and keeps no
// record of its own: it is a reading, not a wait, and holds no work.
const KindLowDiskSpace Kind = "low-disk-space"

// lowDiskSpaceRule is who moves low disk space: the development manager, as she
// moves a failing maintenance step. Everything the harness can do about it is
// inside her authority: asking for a maintenance pass, deciding which stopped
// runs' kept checkouts can go, lowering execution.build_cache_limit_gib, or
// lowering how many heavy checks run at once. Freeing space the factory does
// not hold is the operator's choice about his own files, which is on no reason
// of his closed list, so he is shown the condition and asked nothing.
func lowDiskSpaceRule(Record) (Answer, bool) {
	return owned(MoverDevelopmentManager, "free space the factory holds: ask for a maintenance pass, decide which stopped runs' kept checkouts can go, lower execution.build_cache_limit_gib, or run fewer heavy checks at once; where the factory's share is small, say so in your pass with the figures, since no role deletes files outside the harness's own folders", "")
}
