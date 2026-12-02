package hts

import "strings"

func htStackBannerLines() []string {
	return []string{
		`  _   _ _____   ____  _____   _    ____ _  __`,
		` | | | |_   _| / ___||_   _| / \  / ___| |/ /`,
		` | |_| | | |   \___ \  | |  / _ \| |   | ' / `,
		` |  _  | | |    ___) | | | / ___ \ |___| . \ `,
		` |_| |_| |_|   |____/  |_|/_/   \_\____|_|\_\`,
	}
}

func renderBanner() string {
	var b strings.Builder
	for _, line := range htStackBannerLines() {
		b.WriteString(out.Cyan(line))
		b.WriteByte('\n')
	}
	return b.String()
}
