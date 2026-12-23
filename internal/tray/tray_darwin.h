//go:build darwin && cgo

#ifndef TRAY_DARWIN_H
#define TRAY_DARWIN_H

enum {
	MAC_CMD_REFRESH       = 1,
	MAC_CMD_RELOAD_CONFIG = 2,
	MAC_CMD_COPY_PROMPT   = 3,
	MAC_CMD_TOGGLE_AUTO   = 4,
	MAC_CMD_OPEN_CONFIG   = 5,
	MAC_CMD_QUIT          = 6,
	MAC_CMD_VIEW_BACK     = 7,
	MAC_CMD_VIEW_INFO     = 8,
	MAC_CMD_VIEW_ERROR    = 9,
	MAC_CMD_POPOVER_CLOSE = 10,
	MAC_CMD_CHECK_UPDATE  = 11
};

void macTrayRun(void);
void macTraySetIconRGBA(const unsigned char *rgba, int width, int height);
void macTraySetPopoverJSON(const char *jsonState, int autostartChecked);
void macTrayShowPopover(void);
void macTrayCopyClipboard(const char *text);
void macTrayShowUpdateAlert(const char *title, const char *body, const char *openURL);
void macTrayQuit(void);

extern void goMacTrayOnReady(void);
extern void goMacTrayOnAction(int cmd);
extern void goMacTrayOnSelectCard(char *providerID, char *groupID);

#endif
