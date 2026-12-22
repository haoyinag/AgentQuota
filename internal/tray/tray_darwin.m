//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#include <stdlib.h>
#include <string.h>
#include "tray_darwin.h"

@interface AQMenuTarget : NSObject
- (void)onMenuItem:(id)sender;
@end

@implementation AQMenuTarget
- (void)onMenuItem:(id)sender {
	NSMenuItem *item = (NSMenuItem *)sender;
	int cmd = (int)item.tag;
	dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
		goMacTrayOnAction(cmd);
	});
}
@end

@interface AQAppDelegate : NSObject <NSApplicationDelegate>
@end

static NSStatusItem *gStatusItem = nil;
static NSMenu *gMenu = nil;
static AQMenuTarget *gTarget = nil;

static void rebuildMenuLocked(NSString *headerLine, NSString *encodedItems, BOOL autostartChecked) {
	if (!gMenu || !gTarget) {
		return;
	}
	[gMenu removeAllItems];

	if (headerLine.length > 0) {
		NSMenuItem *hdr = [[NSMenuItem alloc] initWithTitle:headerLine action:nil keyEquivalent:@""];
		[hdr setEnabled:NO];
		[gMenu addItem:hdr];
		[gMenu addItem:[NSMenuItem separatorItem]];
	}

	if (encodedItems.length > 0) {
		NSArray<NSString *> *lines = [encodedItems componentsSeparatedByString:@"\n"];
		for (NSString *line in lines) {
			if (line.length == 0) {
				continue;
			}
			if ([line isEqualToString:@"---"]) {
				[gMenu addItem:[NSMenuItem separatorItem]];
				continue;
			}
			BOOL isHeader = [line hasPrefix:@"H:"];
			NSString *title = line;
			if ([line hasPrefix:@"H:"] || [line hasPrefix:@"I:"]) {
				title = [line substringFromIndex:2];
			}
			NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title action:nil keyEquivalent:@""];
			[item setEnabled:!isHeader];
			[gMenu addItem:item];
		}
	}

	[gMenu addItem:[NSMenuItem separatorItem]];

	NSMenuItem *refreshItem = [[NSMenuItem alloc] initWithTitle:@"立即刷新" action:@selector(onMenuItem:) keyEquivalent:@"r"];
	refreshItem.target = gTarget;
	refreshItem.tag = MAC_CMD_REFRESH;
	[gMenu addItem:refreshItem];

	NSMenuItem *reloadItem = [[NSMenuItem alloc] initWithTitle:@"重载配置" action:@selector(onMenuItem:) keyEquivalent:@""];
	reloadItem.target = gTarget;
	reloadItem.tag = MAC_CMD_RELOAD_CONFIG;
	[gMenu addItem:reloadItem];

	[gMenu addItem:[NSMenuItem separatorItem]];

	NSMenuItem *copyItem = [[NSMenuItem alloc] initWithTitle:@"复制接入新 Agent 提示词" action:@selector(onMenuItem:) keyEquivalent:@""];
	copyItem.target = gTarget;
	copyItem.tag = MAC_CMD_COPY_PROMPT;
	[gMenu addItem:copyItem];

	NSMenuItem *autoItem = [[NSMenuItem alloc] initWithTitle:@"开机自启" action:@selector(onMenuItem:) keyEquivalent:@""];
	autoItem.target = gTarget;
	autoItem.tag = MAC_CMD_TOGGLE_AUTO;
	autoItem.state = autostartChecked ? NSControlStateValueOn : NSControlStateValueOff;
	[gMenu addItem:autoItem];

	NSMenuItem *cfgItem = [[NSMenuItem alloc] initWithTitle:@"打开配置目录" action:@selector(onMenuItem:) keyEquivalent:@""];
	cfgItem.target = gTarget;
	cfgItem.tag = MAC_CMD_OPEN_CONFIG;
	[gMenu addItem:cfgItem];

	[gMenu addItem:[NSMenuItem separatorItem]];

	NSMenuItem *quitItem = [[NSMenuItem alloc] initWithTitle:@"退出 Agent Quota" action:@selector(onMenuItem:) keyEquivalent:@"q"];
	quitItem.target = gTarget;
	quitItem.tag = MAC_CMD_QUIT;
	[gMenu addItem:quitItem];
}

@implementation AQAppDelegate
- (void)applicationDidFinishLaunching:(NSNotification *)notification {
	(void)notification;
	@autoreleasepool {
		gTarget = [[AQMenuTarget alloc] init];
		gMenu = [[NSMenu alloc] initWithTitle:@"Agent Quota"];
		[gMenu setAutoenablesItems:NO];

		gStatusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
		gStatusItem.menu = gMenu;
		if (gStatusItem.button) {
			gStatusItem.button.toolTip = @"Agent Quota";
		}

		rebuildMenuLocked(@"Agent Quota · 正在读取配额...", @"", NO);

		dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
			goMacTrayOnReady();
		});
	}
}
@end

void macTrayRun(void) {
	@autoreleasepool {
		NSApplication *app = [NSApplication sharedApplication];
		[app setActivationPolicy:NSApplicationActivationPolicyAccessory];
		AQAppDelegate *delegate = [[AQAppDelegate alloc] init];
		[app setDelegate:delegate];
		[app run];
	}
}

void macTraySetIconRGBA(const unsigned char *rgba, int width, int height) {
	if (!rgba || width <= 0 || height <= 0) {
		return;
	}
	size_t byteLen = (size_t)width * (size_t)height * 4;
	unsigned char *copyBuf = (unsigned char *)malloc(byteLen);
	if (!copyBuf) {
		return;
	}
	memcpy(copyBuf, rgba, byteLen);

	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			if (gStatusItem && gStatusItem.button) {
				NSBitmapImageRep *rep = [[NSBitmapImageRep alloc]
					initWithBitmapDataPlanes:NULL
					              pixelsWide:width
					              pixelsHigh:height
					           bitsPerSample:8
					         samplesPerPixel:4
					                hasAlpha:YES
					                isPlanar:NO
					          colorSpaceName:NSCalibratedRGBColorSpace
					            bitmapFormat:NSBitmapFormatAlphaNonpremultiplied
					             bytesPerRow:width * 4
					            bitsPerPixel:32];
				if (rep) {
					memcpy([rep bitmapData], copyBuf, byteLen);
					NSImage *img = [[NSImage alloc] initWithSize:NSMakeSize(18.0, 18.0)];
					[img addRepresentation:rep];
					[img setTemplate:NO];
					gStatusItem.button.image = img;
				}
			}
			free(copyBuf);
		}
	});
}

void macTraySetMenu(const char *headerLine, const char *encodedItems, int autostartChecked) {
	char *hdrCopy = headerLine ? strdup(headerLine) : strdup("");
	char *itemsCopy = encodedItems ? strdup(encodedItems) : strdup("");

	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			NSString *hdr = [NSString stringWithUTF8String:hdrCopy ? hdrCopy : ""];
			NSString *items = [NSString stringWithUTF8String:itemsCopy ? itemsCopy : ""];
			rebuildMenuLocked(hdr ? hdr : @"", items ? items : @"", autostartChecked != 0);
			free(hdrCopy);
			free(itemsCopy);
		}
	});
}

void macTrayCopyClipboard(const char *text) {
	if (!text) {
		return;
	}
	char *copyText = strdup(text);
	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			NSString *str = [NSString stringWithUTF8String:copyText ? copyText : ""];
			if (str) {
				NSPasteboard *pb = [NSPasteboard generalPasteboard];
				[pb clearContents];
				[pb setString:str forType:NSPasteboardTypeString];
			}
			free(copyText);
		}
	});
}

void macTrayQuit(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			if (gStatusItem) {
				[[NSStatusBar systemStatusBar] removeStatusItem:gStatusItem];
				gStatusItem = nil;
			}
			[NSApp terminate:nil];
		}
	});
}
