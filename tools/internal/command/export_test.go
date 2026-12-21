package command

func StopGroup(pid int) error { return killGroup(pid) }
