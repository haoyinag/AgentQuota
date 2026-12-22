//go:build darwin && cgo

#ifndef TRAY_DARWIN_H
#define TRAY_DARWIN_H

enum {
	MAC_CMD_REFRESH       = 1,
	MAC_CMD_RELOAD_CONFIG = 2,
	MAC_CMD_COPY_PROMPT   = 3,
	MAC_CMD_TOGGLE_AUTO   = 4,
	MAC_CMD_OPEN_CONFIG   = 5,
	MAC_CMD_QUIT          = 6
};

void macTrayRun(void);
void macTraySetIconRGBA(const unsigned char *rgba, int width, int height);
void macTraySetMenu(const char *headerLine, const char *encodedItems, int autostartChecked);
void macTrayCopyClipboard(const char *text);
void macTrayQuit(void);

extern void goMacTrayOnReady(void);
extern void goMacTrayOnAction(int cmd);

#endif
