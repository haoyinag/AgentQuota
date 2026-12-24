//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#include <stdlib.h>
#include <string.h>
#include "tray_darwin.h"

static const CGFloat kPopoverWidth = 356.0;
static const CGFloat kPopoverMinHeight = 168.0;
static const CGFloat kPopoverMaxHeight = 520.0;
static const CGFloat kPadX = 14.0;

@interface AQHitTarget : NSObject
@property (nonatomic, assign) NSRect rect;
@property (nonatomic, assign) int cmd;
@property (nonatomic, copy) NSString *providerID;
@property (nonatomic, copy) NSString *groupID;
@property (nonatomic, assign) BOOL isMenuTrigger;
@property (nonatomic, assign) BOOL isCard;
@end

@implementation AQHitTarget
@end

static NSColor *aqStatusColor(NSString *status) {
	if ([status isEqualToString:@"crit"]) {
		return [NSColor systemRedColor];
	}
	if ([status isEqualToString:@"warn"]) {
		return [NSColor systemOrangeColor];
	}
	if ([status isEqualToString:@"ok"]) {
		return [NSColor systemGreenColor];
	}
	return [NSColor secondaryLabelColor];
}

static CGFloat aqMeasureTextHeight(NSString *text, NSFont *font, CGFloat maxWidth) {
	if (!text || text.length == 0 || maxWidth <= 8.0) {
		return 16.0;
	}
	NSMutableParagraphStyle *ps = [[NSMutableParagraphStyle alloc] init];
	ps.lineBreakMode = NSLineBreakByWordWrapping;
	NSDictionary *attrs = @{
		NSFontAttributeName: font,
		NSParagraphStyleAttributeName: ps
	};
	NSRect r = [text boundingRectWithSize:NSMakeSize(maxWidth, 1000.0)
	                              options:(NSStringDrawingUsesLineFragmentOrigin | NSStringDrawingUsesFontLeading)
	                           attributes:attrs];
	return ceil(r.size.height);
}

static void aqDrawText(NSString *text, NSRect rect, NSFont *font, NSColor *color, NSTextAlignment align, NSLineBreakMode mode) {
	if (!text || text.length == 0) {
		return;
	}
	NSMutableParagraphStyle *ps = [[NSMutableParagraphStyle alloc] init];
	ps.alignment = align;
	ps.lineBreakMode = mode;
	NSDictionary *attrs = @{
		NSFontAttributeName: font,
		NSForegroundColorAttributeName: color,
		NSParagraphStyleAttributeName: ps
	};
	[text drawInRect:rect withAttributes:attrs];
}

static void aqFillRoundedRect(NSRect rect, CGFloat radius, NSColor *fillColor, NSColor *strokeColor) {
	NSBezierPath *path = [NSBezierPath bezierPathWithRoundedRect:rect xRadius:radius yRadius:radius];
	if (fillColor) {
		[fillColor setFill];
		[path fill];
	}
	if (strokeColor) {
		[strokeColor setStroke];
		[path setLineWidth:1.0];
		[path stroke];
	}
}

static NSMenu *gMenu = nil;

@interface AQPopoverView : NSView
@property (nonatomic, strong) NSDictionary *state;
@property (nonatomic, strong) NSMutableArray<AQHitTarget *> *hitTargets;
@property (nonatomic, assign) NSInteger hoveredIndex;
@property (nonatomic, strong) NSTrackingArea *trackingArea;
- (CGFloat)preferredHeight;
@end

@implementation AQPopoverView

- (instancetype)initWithFrame:(NSRect)frameRect {
	self = [super initWithFrame:frameRect];
	if (self) {
		_hitTargets = [NSMutableArray array];
		_hoveredIndex = -1;
	}
	return self;
}

- (BOOL)isFlipped {
	return YES;
}

- (void)updateTrackingAreas {
	[super updateTrackingAreas];
	if (self.trackingArea) {
		[self removeTrackingArea:self.trackingArea];
	}
	NSTrackingAreaOptions opts = NSTrackingMouseMoved | NSTrackingMouseEnteredAndExited | NSTrackingActiveAlways | NSTrackingInVisibleRect;
	self.trackingArea = [[NSTrackingArea alloc] initWithRect:self.bounds options:opts owner:self userInfo:nil];
	[self addTrackingArea:self.trackingArea];
}

- (void)mouseMoved:(NSEvent *)event {
	NSPoint pt = [self convertPoint:event.locationInWindow fromView:nil];
	NSInteger found = -1;
	for (NSInteger i = (NSInteger)self.hitTargets.count - 1; i >= 0; i--) {
		if (NSPointInRect(pt, self.hitTargets[i].rect)) {
			found = i;
			break;
		}
	}
	if (found != self.hoveredIndex) {
		self.hoveredIndex = found;
		[self setNeedsDisplay:YES];
	}
}

- (void)mouseExited:(NSEvent *)event {
	(void)event;
	if (self.hoveredIndex != -1) {
		self.hoveredIndex = -1;
		[self setNeedsDisplay:YES];
	}
}

- (void)mouseUp:(NSEvent *)event {
	NSPoint pt = [self convertPoint:event.locationInWindow fromView:nil];
	for (NSInteger i = (NSInteger)self.hitTargets.count - 1; i >= 0; i--) {
		AQHitTarget *t = self.hitTargets[i];
		if (!NSPointInRect(pt, t.rect)) {
			continue;
		}
		if (t.isMenuTrigger && gMenu) {
			[gMenu popUpMenuPositioningItem:nil atLocation:NSMakePoint(t.rect.origin.x, NSMaxY(t.rect) + 4.0) inView:self];
			return;
		}
		if (t.isCard && t.providerID.length > 0 && t.groupID.length > 0) {
			char *pCopy = strdup(t.providerID.UTF8String);
			char *gCopy = strdup(t.groupID.UTF8String);
			dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
				goMacTrayOnSelectCard(pCopy, gCopy);
				free(pCopy);
				free(gCopy);
			});
			return;
		}
		if (t.cmd > 0) {
			int cmd = t.cmd;
			dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
				goMacTrayOnAction(cmd);
			});
			return;
		}
	}
}

- (CGFloat)preferredHeight {
	NSDictionary *st = self.state;
	if (!st) {
		return kPopoverMinHeight;
	}
	NSString *view = st[@"view"] ?: @"list";
	CGFloat y = 44.0; // header height
	CGFloat contentW = kPopoverWidth - kPadX * 2.0;

	if ([view isEqualToString:@"list"]) {
		NSArray *cards = st[@"cards"];
		if (cards.count == 0) {
			y += 58.0;
		} else {
			for (NSDictionary *card in cards) {
				NSArray *buckets = card[@"buckets"];
				NSUInteger rowCount = MAX((NSUInteger)1, buckets.count);
				y += 32.0 + (CGFloat)rowCount * 24.0 + 10.0 + 8.0;
			}
		}
		NSArray *errs = st[@"errors"];
		if (errs.count > 0) {
			y += 40.0;
		}
	} else if ([view isEqualToString:@"detail"]) {
		NSDictionary *detail = st[@"detail"];
		NSArray *buckets = detail[@"buckets"];
		y += 32.0 + MAX((NSUInteger)1, buckets.count) * 26.0 + 12.0;

		NSDictionary *sp = detail[@"sparkline"];
		if (sp) {
			if ([sp[@"has_chart"] boolValue]) {
				y += 96.0;
			} else {
				y += 30.0;
			}
		}

		NSArray *lines = detail[@"meta_lines"];
		NSFont *metaFont = [NSFont systemFontOfSize:11.5 weight:NSFontWeightRegular];
		y += 8.0;
		for (NSString *line in lines) {
			y += aqMeasureTextHeight(line, metaFont, contentW - 20.0) + 6.0;
		}
		y += 14.0;
	} else if ([view isEqualToString:@"error"]) {
		NSArray *errs = st[@"errors"];
		NSFont *msgFont = [NSFont systemFontOfSize:11.5 weight:NSFontWeightRegular];
		if (errs.count == 0) {
			y += 50.0;
		} else {
			for (NSDictionary *err in errs) {
				NSString *msg = err[@"message"] ?: @"";
				y += 28.0 + aqMeasureTextHeight(msg, msgFont, contentW - 24.0) + 18.0;
			}
		}
		y += 42.0; // action buttons row
	} else if ([view isEqualToString:@"info"]) {
		NSDictionary *info = st[@"info"];
		NSArray *lines = info[@"lines"];
		NSFont *bodyFont = [NSFont systemFontOfSize:11.5 weight:NSFontWeightRegular];
		y += 26.0; // version row
		for (NSString *line in lines) {
			y += aqMeasureTextHeight(line, bodyFont, contentW - 20.0) + 6.0;
		}
		NSString *cfgDir = info[@"config_dir"] ?: @"";
		if (cfgDir.length > 0) {
			y += aqMeasureTextHeight([@"配置目录：" stringByAppendingString:cfgDir], bodyFont, contentW - 20.0) + 10.0;
		}
		y += 44.0; // action buttons row
	}

	y += 34.0; // footer
	if (y < kPopoverMinHeight) {
		y = kPopoverMinHeight;
	}
	return y;
}

- (void)addHitRect:(NSRect)rect cmd:(int)cmd providerID:(NSString *)pid groupID:(NSString *)gid isCard:(BOOL)isCard isMenu:(BOOL)isMenu {
	AQHitTarget *t = [[AQHitTarget alloc] init];
	t.rect = rect;
	t.cmd = cmd;
	t.providerID = pid;
	t.groupID = gid;
	t.isCard = isCard;
	t.isMenuTrigger = isMenu;
	[self.hitTargets addObject:t];
}

- (BOOL)isHitIndexHovered:(NSUInteger)idx {
	return self.hoveredIndex == (NSInteger)idx;
}

- (void)drawPillButton:(NSRect)rect title:(NSString *)title active:(BOOL)active accent:(NSColor *)accent cmd:(int)cmd isMenu:(BOOL)isMenu {
	NSUInteger idx = self.hitTargets.count;
	[self addHitRect:rect cmd:cmd providerID:nil groupID:nil isCard:NO isMenu:isMenu];
	BOOL hovered = [self isHitIndexHovered:idx];

	NSColor *bg = nil;
	NSColor *fg = [NSColor labelColor];
	if (active && accent) {
		bg = [accent colorWithAlphaComponent:0.22];
		fg = accent;
	} else if (hovered) {
		bg = [[NSColor labelColor] colorWithAlphaComponent:0.10];
	} else {
		bg = [[NSColor labelColor] colorWithAlphaComponent:0.05];
	}
	aqFillRoundedRect(rect, 6.0, bg, nil);
	NSFont *font = [NSFont systemFontOfSize:11.5 weight:NSFontWeightMedium];
	aqDrawText(title, NSMakeRect(rect.origin.x, rect.origin.y + (rect.size.height - 15.0) * 0.5, rect.size.width, 16.0), font, fg, NSTextAlignmentCenter, NSLineBreakByTruncatingTail);
}

- (void)drawBucketRow:(NSDictionary *)b atY:(CGFloat)y left:(CGFloat)left width:(CGFloat)width {
	NSString *label = b[@"label"] ?: @"";
	NSString *valText = b[@"value_text"] ?: @"";
	NSString *resetText = b[@"reset_text"] ?: @"";
	BOOL isPct = [b[@"is_percent"] boolValue];
	double pct = [b[@"percent"] doubleValue];
	NSColor *barColor = aqStatusColor(b[@"status"] ?: @"ok");

	NSFont *lblFont = [NSFont systemFontOfSize:11.5 weight:NSFontWeightMedium];
	NSFont *valFont = [NSFont monospacedDigitSystemFontOfSize:11.5 weight:NSFontWeightSemibold];
	NSFont *rstFont = [NSFont monospacedDigitSystemFontOfSize:10.5 weight:NSFontWeightRegular];

	CGFloat lblW = 36.0;
	aqDrawText(label, NSMakeRect(left, y + 3.0, lblW, 16.0), lblFont, [NSColor secondaryLabelColor], NSTextAlignmentLeft, NSLineBreakByTruncatingTail);

	NSString *rightText = valText;
	if (resetText.length > 0) {
		rightText = [NSString stringWithFormat:@"%@ · %@", valText, resetText];
	}

	if (isPct) {
		CGFloat rightW = 94.0;
		CGFloat barX = left + lblW + 4.0;
		CGFloat barW = width - lblW - rightW - 10.0;
		if (barW > 30.0) {
			NSRect track = NSMakeRect(barX, y + 7.5, barW, 6.0);
			aqFillRoundedRect(track, 3.0, [[NSColor labelColor] colorWithAlphaComponent:0.10], nil);
			CGFloat fillW = barW * (CGFloat)(fmax(0.0, fmin(100.0, pct)) / 100.0);
			if (fillW > 0.5) {
				if (fillW < 5.0) {
					fillW = 5.0;
				}
				aqFillRoundedRect(NSMakeRect(barX, y + 7.5, fillW, 6.0), 3.0, barColor, nil);
			}
		}
		aqDrawText(rightText, NSMakeRect(left + width - rightW, y + 3.0, rightW, 16.0), valFont, [NSColor labelColor], NSTextAlignmentRight, NSLineBreakByTruncatingTail);
	} else {
		aqDrawText(rightText, NSMakeRect(left + lblW + 6.0, y + 3.0, width - lblW - 6.0, 16.0), valFont, [NSColor labelColor], NSTextAlignmentRight, NSLineBreakByTruncatingTail);
	}
	(void)rstFont;
}

- (void)drawRect:(NSRect)dirtyRect {
	(void)dirtyRect;
	[self.hitTargets removeAllObjects];

	NSDictionary *st = self.state;
	if (!st) {
		return;
	}

	NSString *view = st[@"view"] ?: @"list";
	BOOL hasErrors = [st[@"has_errors"] boolValue];
	CGFloat contentW = self.bounds.size.width - kPadX * 2.0;

	// --- Header ---
	CGFloat hdrY = 10.0;
	if (![view isEqualToString:@"list"]) {
		[self drawPillButton:NSMakeRect(kPadX, hdrY, 64.0, 24.0) title:@"← 返回" active:NO accent:nil cmd:MAC_CMD_VIEW_BACK isMenu:NO];
	} else {
		NSString *title = st[@"title"] ?: @"Agent Quota";
		NSString *ver = st[@"version"] ?: @"";
		aqDrawText(title, NSMakeRect(kPadX, hdrY + 2.0, 120.0, 20.0), [NSFont systemFontOfSize:13.5 weight:NSFontWeightSemibold], [NSColor labelColor], NSTextAlignmentLeft, NSLineBreakByTruncatingTail);
		if (ver.length > 0) {
			aqDrawText(ver, NSMakeRect(kPadX + 92.0, hdrY + 4.0, 68.0, 16.0), [NSFont monospacedDigitSystemFontOfSize:10.5 weight:NSFontWeightRegular], [NSColor tertiaryLabelColor], NSTextAlignmentLeft, NSLineBreakByTruncatingTail);
		}
	}

	CGFloat btnRight = self.bounds.size.width - kPadX;
	[self drawPillButton:NSMakeRect(btnRight - 26.0, hdrY, 26.0, 24.0) title:@"↻" active:NO accent:nil cmd:MAC_CMD_REFRESH isMenu:NO];
	btnRight -= 32.0;
	[self drawPillButton:NSMakeRect(btnRight - 26.0, hdrY, 26.0, 24.0) title:@"?" active:[view isEqualToString:@"info"] accent:[NSColor controlAccentColor] cmd:MAC_CMD_VIEW_INFO isMenu:NO];
	btnRight -= 32.0;
	if (hasErrors) {
		[self drawPillButton:NSMakeRect(btnRight - 26.0, hdrY, 26.0, 24.0) title:@"!" active:[view isEqualToString:@"error"] accent:[NSColor systemOrangeColor] cmd:MAC_CMD_VIEW_ERROR isMenu:NO];
	}

	// Header divider
	[[[NSColor separatorColor] colorWithAlphaComponent:0.45] setFill];
	NSRectFill(NSMakeRect(kPadX, 40.0, contentW, 1.0));

	CGFloat y = 48.0;

	if ([view isEqualToString:@"list"]) {
		NSArray *cards = st[@"cards"];
		if (cards.count == 0) {
			NSRect emptyRect = NSMakeRect(kPadX, y, contentW, 48.0);
			aqFillRoundedRect(emptyRect, 10.0, [[NSColor labelColor] colorWithAlphaComponent:0.04], nil);
			aqDrawText(@"暂未检测到活跃 AI 配额数据源", NSMakeRect(kPadX + 12.0, y + 15.0, contentW - 24.0, 18.0), [NSFont systemFontOfSize:12.0 weight:NSFontWeightRegular], [NSColor secondaryLabelColor], NSTextAlignmentCenter, NSLineBreakByTruncatingTail);
			y += 56.0;
		} else {
			for (NSDictionary *card in cards) {
				NSArray *buckets = card[@"buckets"];
				NSUInteger rowCount = MAX((NSUInteger)1, buckets.count);
				CGFloat cardH = 32.0 + (CGFloat)rowCount * 24.0 + 8.0;
				NSRect cardRect = NSMakeRect(kPadX, y, contentW, cardH);

				NSUInteger hitIdx = self.hitTargets.count;
				[self addHitRect:cardRect cmd:0 providerID:(card[@"provider_id"] ?: @"") groupID:(card[@"group_id"] ?: @"") isCard:YES isMenu:NO];
				BOOL hovered = [self isHitIndexHovered:hitIdx];

				NSColor *cardBg = hovered
					? [[NSColor labelColor] colorWithAlphaComponent:0.09]
					: [[NSColor labelColor] colorWithAlphaComponent:0.045];
				NSColor *cardBorder = hovered
					? [[NSColor controlAccentColor] colorWithAlphaComponent:0.35]
					: [[NSColor separatorColor] colorWithAlphaComponent:0.25];
				aqFillRoundedRect(cardRect, 10.0, cardBg, cardBorder);

				// Status dot
				NSColor *dotColor = aqStatusColor(card[@"status"] ?: @"unknown");
				NSBezierPath *dot = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(cardRect.origin.x + 11.0, y + 12.0, 7.0, 7.0)];
				[dotColor setFill];
				[dot fill];

				NSString *heading = card[@"heading"] ?: @"";
				if ([card[@"stale"] boolValue]) {
					heading = [heading stringByAppendingString:@" (缓存)"];
				}
				aqDrawText(heading, NSMakeRect(cardRect.origin.x + 24.0, y + 7.5, contentW - 96.0, 17.0), [NSFont systemFontOfSize:12.5 weight:NSFontWeightSemibold], [NSColor labelColor], NSTextAlignmentLeft, NSLineBreakByTruncatingTail);

				NSString *badge = card[@"source_badge"] ?: @"";
				if (badge.length > 0) {
					NSRect badgeRect = NSMakeRect(NSMaxX(cardRect) - 58.0, y + 8.0, 34.0, 16.0);
					aqFillRoundedRect(badgeRect, 4.0, [[NSColor labelColor] colorWithAlphaComponent:0.07], nil);
					aqDrawText(badge, NSMakeRect(badgeRect.origin.x, badgeRect.origin.y + 1.0, badgeRect.size.width, 14.0), [NSFont systemFontOfSize:9.5 weight:NSFontWeightMedium], [NSColor secondaryLabelColor], NSTextAlignmentCenter, NSLineBreakByTruncatingTail);
				}

				aqDrawText(@"›", NSMakeRect(NSMaxX(cardRect) - 20.0, y + 6.0, 14.0, 18.0), [NSFont systemFontOfSize:14.0 weight:NSFontWeightMedium], [NSColor tertiaryLabelColor], NSTextAlignmentCenter, NSLineBreakByClipping);

				CGFloat rowY = y + 30.0;
				for (NSDictionary *b in buckets) {
					[self drawBucketRow:b atY:rowY left:(cardRect.origin.x + 12.0) width:(contentW - 24.0)];
					rowY += 24.0;
				}
				y += cardH + 8.0;
			}
		}

		NSArray *errs = st[@"errors"];
		if (errs.count > 0) {
			NSDictionary *firstErr = errs[0];
			NSString *bannerText = [NSString stringWithFormat:@"⚠ %@：%@", firstErr[@"provider_name"] ?: @"", firstErr[@"short_message"] ?: @""];
			if (errs.count > 1) {
				bannerText = [bannerText stringByAppendingFormat:@" (+%lu)", (unsigned long)(errs.count - 1)];
			}
			NSRect errRect = NSMakeRect(kPadX, y, contentW, 32.0);
			NSUInteger hitIdx = self.hitTargets.count;
			[self addHitRect:errRect cmd:MAC_CMD_VIEW_ERROR providerID:nil groupID:nil isCard:NO isMenu:NO];
			BOOL hovered = [self isHitIndexHovered:hitIdx];
			NSColor *bg = [[NSColor systemOrangeColor] colorWithAlphaComponent:(hovered ? 0.22 : 0.14)];
			aqFillRoundedRect(errRect, 8.0, bg, [[NSColor systemOrangeColor] colorWithAlphaComponent:0.35]);
			aqDrawText(bannerText, NSMakeRect(errRect.origin.x + 10.0, y + 8.0, contentW - 32.0, 16.0), [NSFont systemFontOfSize:11.0 weight:NSFontWeightMedium], [NSColor labelColor], NSTextAlignmentLeft, NSLineBreakByTruncatingTail);
			aqDrawText(@"›", NSMakeRect(NSMaxX(errRect) - 18.0, y + 6.0, 12.0, 18.0), [NSFont systemFontOfSize:13.0 weight:NSFontWeightMedium], [NSColor secondaryLabelColor], NSTextAlignmentCenter, NSLineBreakByClipping);
			y += 38.0;
		}
	} else if ([view isEqualToString:@"detail"]) {
		NSDictionary *detail = st[@"detail"];
		if (detail) {
			NSColor *dotColor = aqStatusColor(detail[@"status"] ?: @"unknown");
			NSBezierPath *dot = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(kPadX + 2.0, y + 5.0, 8.0, 8.0)];
			[dotColor setFill];
			[dot fill];

			NSString *heading = detail[@"heading"] ?: @"";
			aqDrawText(heading, NSMakeRect(kPadX + 16.0, y, contentW - 56.0, 19.0), [NSFont systemFontOfSize:13.5 weight:NSFontWeightSemibold], [NSColor labelColor], NSTextAlignmentLeft, NSLineBreakByTruncatingTail);

			NSString *badge = detail[@"source_badge"] ?: @"";
			if (badge.length > 0) {
				NSRect badgeRect = NSMakeRect(kPadX + contentW - 36.0, y + 1.0, 36.0, 16.0);
				aqFillRoundedRect(badgeRect, 4.0, [[NSColor labelColor] colorWithAlphaComponent:0.07], nil);
				aqDrawText(badge, NSMakeRect(badgeRect.origin.x, badgeRect.origin.y + 1.0, badgeRect.size.width, 14.0), [NSFont systemFontOfSize:9.5 weight:NSFontWeightMedium], [NSColor secondaryLabelColor], NSTextAlignmentCenter, NSLineBreakByTruncatingTail);
			}
			y += 26.0;

			NSArray *buckets = detail[@"buckets"];
			NSRect bucketBox = NSMakeRect(kPadX, y, contentW, MAX((NSUInteger)1, buckets.count) * 26.0 + 10.0);
			aqFillRoundedRect(bucketBox, 10.0, [[NSColor labelColor] colorWithAlphaComponent:0.045], [[NSColor separatorColor] colorWithAlphaComponent:0.22]);
			CGFloat rowY = y + 6.0;
			for (NSDictionary *b in buckets) {
				[self drawBucketRow:b atY:rowY left:(kPadX + 10.0) width:(contentW - 20.0)];
				rowY += 26.0;
			}
			y = NSMaxY(bucketBox) + 10.0;

			// 24h Sparkline
			NSDictionary *sp = detail[@"sparkline"];
			if (sp) {
				BOOL hasChart = [sp[@"has_chart"] boolValue];
				NSArray *pts = sp[@"points"];
				if (hasChart && pts.count >= 2) {
					NSRect spBox = NSMakeRect(kPadX, y, contentW, 88.0);
					aqFillRoundedRect(spBox, 10.0, [[NSColor labelColor] colorWithAlphaComponent:0.04], [[NSColor separatorColor] colorWithAlphaComponent:0.20]);

					NSString *sumText = sp[@"summary_text"] ?: @"24h 趋势";
					NSString *deltaText = sp[@"delta_label"] ?: @"";
					aqDrawText(sumText, NSMakeRect(spBox.origin.x + 10.0, y + 6.0, contentW - 86.0, 14.0), [NSFont systemFontOfSize:10.5 weight:NSFontWeightMedium], [NSColor secondaryLabelColor], NSTextAlignmentLeft, NSLineBreakByTruncatingTail);
					aqDrawText(deltaText, NSMakeRect(NSMaxX(spBox) - 76.0, y + 6.0, 66.0, 14.0), [NSFont monospacedDigitSystemFontOfSize:10.5 weight:NSFontWeightSemibold], [NSColor controlAccentColor], NSTextAlignmentRight, NSLineBreakByTruncatingTail);

					CGFloat plotX = spBox.origin.x + 42.0;
					CGFloat plotY = y + 24.0;
					CGFloat plotW = contentW - 52.0;
					CGFloat plotH = 42.0;

					// Gridlines
					[[[NSColor separatorColor] colorWithAlphaComponent:0.25] setStroke];
					for (int g = 0; g < 3; g++) {
						CGFloat gy = plotY + plotH * (CGFloat)g * 0.5;
						NSBezierPath *gl = [NSBezierPath bezierPath];
						[gl moveToPoint:NSMakePoint(plotX, gy)];
						[gl lineToPoint:NSMakePoint(plotX + plotW, gy)];
						[gl setLineWidth:0.75];
						[gl stroke];
					}

					// Y labels
					aqDrawText(sp[@"max_label"] ?: @"", NSMakeRect(spBox.origin.x + 6.0, plotY - 5.0, 34.0, 12.0), [NSFont monospacedDigitSystemFontOfSize:9.0 weight:NSFontWeightRegular], [NSColor tertiaryLabelColor], NSTextAlignmentRight, NSLineBreakByClipping);
					aqDrawText(sp[@"min_label"] ?: @"", NSMakeRect(spBox.origin.x + 6.0, plotY + plotH - 7.0, 34.0, 12.0), [NSFont monospacedDigitSystemFontOfSize:9.0 weight:NSFontWeightRegular], [NSColor tertiaryLabelColor], NSTextAlignmentRight, NSLineBreakByClipping);

					double minV = [sp[@"min_val"] doubleValue];
					double maxV = [sp[@"max_val"] doubleValue];
					double span = maxV - minV;
					if (span < 0.001) {
						span = 1.0;
					}

					NSBezierPath *linePath = [NSBezierPath bezierPath];
					NSBezierPath *areaPath = [NSBezierPath bezierPath];
					for (NSUInteger i = 0; i < pts.count; i++) {
						double v = [pts[i] doubleValue];
						CGFloat px = plotX + plotW * ((CGFloat)i / (CGFloat)(pts.count - 1));
						CGFloat norm = (CGFloat)((v - minV) / span);
						CGFloat py = plotY + plotH * (1.0 - norm);
						if (i == 0) {
							[linePath moveToPoint:NSMakePoint(px, py)];
							[areaPath moveToPoint:NSMakePoint(px, plotY + plotH)];
							[areaPath lineToPoint:NSMakePoint(px, py)];
						} else {
							[linePath lineToPoint:NSMakePoint(px, py)];
							[areaPath lineToPoint:NSMakePoint(px, py)];
						}
					}
					[areaPath lineToPoint:NSMakePoint(plotX + plotW, plotY + plotH)];
					[areaPath closePath];

					[[[NSColor controlAccentColor] colorWithAlphaComponent:0.16] setFill];
					[areaPath fill];
					[[NSColor controlAccentColor] setStroke];
					[linePath setLineWidth:1.75];
					[linePath setLineJoinStyle:NSLineJoinStyleRound];
					[linePath stroke];

					// X labels
					aqDrawText(sp[@"start_label"] ?: @"", NSMakeRect(plotX, plotY + plotH + 4.0, 80.0, 12.0), [NSFont monospacedDigitSystemFontOfSize:9.0 weight:NSFontWeightRegular], [NSColor tertiaryLabelColor], NSTextAlignmentLeft, NSLineBreakByClipping);
					aqDrawText(sp[@"end_label"] ?: @"", NSMakeRect(plotX + plotW - 80.0, plotY + plotH + 4.0, 80.0, 12.0), [NSFont monospacedDigitSystemFontOfSize:9.0 weight:NSFontWeightRegular], [NSColor tertiaryLabelColor], NSTextAlignmentRight, NSLineBreakByClipping);

					y = NSMaxY(spBox) + 10.0;
				} else {
					NSString *sumText = sp[@"summary_text"] ?: @"历史趋势采集中";
					aqDrawText(sumText, NSMakeRect(kPadX + 4.0, y, contentW - 8.0, 18.0), [NSFont systemFontOfSize:11.0 weight:NSFontWeightRegular], [NSColor tertiaryLabelColor], NSTextAlignmentLeft, NSLineBreakByTruncatingTail);
					y += 24.0;
				}
			}

			// Meta lines
			NSArray *lines = detail[@"meta_lines"];
			NSFont *metaFont = [NSFont systemFontOfSize:11.5 weight:NSFontWeightRegular];
			for (NSString *line in lines) {
				CGFloat h = aqMeasureTextHeight(line, metaFont, contentW - 12.0);
				aqDrawText(line, NSMakeRect(kPadX + 6.0, y, contentW - 12.0, h + 2.0), metaFont, [NSColor secondaryLabelColor], NSTextAlignmentLeft, NSLineBreakByWordWrapping);
				y += h + 6.0;
			}
		}
	} else if ([view isEqualToString:@"error"]) {
		NSArray *errs = st[@"errors"];
		NSFont *msgFont = [NSFont systemFontOfSize:11.5 weight:NSFontWeightRegular];
		if (errs.count == 0) {
			aqDrawText(@"当前所有数据源均正常，无异常提示。", NSMakeRect(kPadX + 6.0, y + 10.0, contentW - 12.0, 20.0), [NSFont systemFontOfSize:12.0 weight:NSFontWeightRegular], [NSColor secondaryLabelColor], NSTextAlignmentCenter, NSLineBreakByTruncatingTail);
			y += 44.0;
		} else {
			for (NSDictionary *err in errs) {
				NSString *name = err[@"provider_name"] ?: @"";
				NSString *msg = err[@"message"] ?: @"";
				CGFloat msgH = aqMeasureTextHeight(msg, msgFont, contentW - 24.0);
				CGFloat boxH = 26.0 + msgH + 12.0;
				NSRect box = NSMakeRect(kPadX, y, contentW, boxH);
				aqFillRoundedRect(box, 10.0, [[NSColor systemOrangeColor] colorWithAlphaComponent:0.12], [[NSColor systemOrangeColor] colorWithAlphaComponent:0.32]);
				aqDrawText([@"⚠ " stringByAppendingString:name], NSMakeRect(kPadX + 12.0, y + 8.0, contentW - 24.0, 16.0), [NSFont systemFontOfSize:12.0 weight:NSFontWeightSemibold], [NSColor labelColor], NSTextAlignmentLeft, NSLineBreakByTruncatingTail);
				aqDrawText(msg, NSMakeRect(kPadX + 12.0, y + 26.0, contentW - 24.0, msgH + 2.0), msgFont, [NSColor secondaryLabelColor], NSTextAlignmentLeft, NSLineBreakByWordWrapping);
				y += boxH + 8.0;
			}
		}
		CGFloat halfW = (contentW - 8.0) * 0.5;
		[self drawPillButton:NSMakeRect(kPadX, y + 4.0, halfW, 28.0) title:@"复制接入提示词" active:YES accent:[NSColor controlAccentColor] cmd:MAC_CMD_COPY_PROMPT isMenu:NO];
		[self drawPillButton:NSMakeRect(kPadX + halfW + 8.0, y + 4.0, halfW, 28.0) title:@"立即刷新检测" active:NO accent:nil cmd:MAC_CMD_REFRESH isMenu:NO];
		y += 38.0;
	} else if ([view isEqualToString:@"info"]) {
		NSDictionary *info = st[@"info"];
		NSFont *bodyFont = [NSFont systemFontOfSize:11.5 weight:NSFontWeightRegular];
		NSString *verTitle = [NSString stringWithFormat:@"Agent Quota %@", info[@"version"] ?: @""];
		aqDrawText(verTitle, NSMakeRect(kPadX + 4.0, y, contentW - 8.0, 18.0), [NSFont systemFontOfSize:13.0 weight:NSFontWeightSemibold], [NSColor labelColor], NSTextAlignmentLeft, NSLineBreakByTruncatingTail);
		y += 24.0;

		NSArray *lines = info[@"lines"];
		for (NSString *line in lines) {
			CGFloat h = aqMeasureTextHeight(line, bodyFont, contentW - 12.0);
			aqDrawText(line, NSMakeRect(kPadX + 4.0, y, contentW - 12.0, h + 2.0), bodyFont, [NSColor secondaryLabelColor], NSTextAlignmentLeft, NSLineBreakByWordWrapping);
			y += h + 6.0;
		}
		NSString *cfgDir = info[@"config_dir"] ?: @"";
		if (cfgDir.length > 0) {
			NSString *cfgLine = [@"配置目录：" stringByAppendingString:cfgDir];
			CGFloat h = aqMeasureTextHeight(cfgLine, bodyFont, contentW - 12.0);
			aqDrawText(cfgLine, NSMakeRect(kPadX + 4.0, y + 2.0, contentW - 12.0, h + 2.0), bodyFont, [NSColor tertiaryLabelColor], NSTextAlignmentLeft, NSLineBreakByWordWrapping);
			y += h + 10.0;
		}

		CGFloat halfW = (contentW - 8.0) * 0.5;
		[self drawPillButton:NSMakeRect(kPadX, y + 4.0, halfW, 28.0) title:@"复制接入提示词" active:YES accent:[NSColor controlAccentColor] cmd:MAC_CMD_COPY_PROMPT isMenu:NO];
		[self drawPillButton:NSMakeRect(kPadX + halfW + 8.0, y + 4.0, halfW, 28.0) title:@"打开配置目录" active:NO accent:nil cmd:MAC_CMD_OPEN_CONFIG isMenu:NO];
		y += 38.0;
	}

	// --- Footer ---
	CGFloat footerY = self.bounds.size.height - 30.0;
	[[[NSColor separatorColor] colorWithAlphaComponent:0.35] setFill];
	NSRectFill(NSMakeRect(kPadX, footerY - 4.0, contentW, 1.0));

	NSString *toast = st[@"copy_feedback"] ?: @"";
	NSString *footerLeft = toast.length > 0 ? toast : (st[@"updated_at"] ?: @"");
	NSColor *footerColor = toast.length > 0 ? [NSColor systemGreenColor] : [NSColor tertiaryLabelColor];
	aqDrawText(footerLeft, NSMakeRect(kPadX, footerY + 4.0, contentW - 44.0, 16.0), [NSFont systemFontOfSize:10.5 weight:NSFontWeightMedium], footerColor, NSTextAlignmentLeft, NSLineBreakByTruncatingTail);

	[self drawPillButton:NSMakeRect(self.bounds.size.width - kPadX - 30.0, footerY + 1.0, 30.0, 22.0) title:@"⋯" active:NO accent:nil cmd:0 isMenu:YES];
}

@end

@interface AQPopoverViewController : NSViewController
@property (nonatomic, strong) AQPopoverView *contentCanvas;
@property (nonatomic, strong) NSScrollView *scrollView;
@end

@implementation AQPopoverViewController

- (void)loadView {
	NSVisualEffectView *vev = [[NSVisualEffectView alloc] initWithFrame:NSMakeRect(0, 0, kPopoverWidth, kPopoverMinHeight)];
	vev.material = NSVisualEffectMaterialPopover;
	vev.blendingMode = NSVisualEffectBlendingModeBehindWindow;
	vev.state = NSVisualEffectStateActive;
	vev.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;

	self.scrollView = [[NSScrollView alloc] initWithFrame:vev.bounds];
	self.scrollView.drawsBackground = NO;
	self.scrollView.hasVerticalScroller = YES;
	self.scrollView.autohidesScrollers = YES;
	self.scrollView.borderType = NSNoBorder;
	self.scrollView.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;

	self.contentCanvas = [[AQPopoverView alloc] initWithFrame:vev.bounds];
	self.scrollView.documentView = self.contentCanvas;
	[vev addSubview:self.scrollView];
	self.view = vev;
}

@end

@interface AQMenuTarget : NSObject
- (void)onStatusBarClick:(id)sender;
- (void)onMenuItem:(id)sender;
@end

static NSStatusItem *gStatusItem = nil;
static AQMenuTarget *gTarget = nil;
static NSPopover *gPopover = nil;
static AQPopoverViewController *gPopoverVC = nil;
static id gGlobalClickMonitor = nil;
static id gLocalKeyMonitor = nil;
static BOOL gMenuOpen = NO;
static NSInteger gLastAutostartState = -1;

static void stopPopoverMonitorsOnMain(void) {
	if (gGlobalClickMonitor) {
		[NSEvent removeMonitor:gGlobalClickMonitor];
		gGlobalClickMonitor = nil;
	}
	if (gLocalKeyMonitor) {
		[NSEvent removeMonitor:gLocalKeyMonitor];
		gLocalKeyMonitor = nil;
	}
}

static void closePopoverOnMain(void) {
	stopPopoverMonitorsOnMain();
	if (gPopover && gPopover.isShown) {
		[gPopover performClose:nil];
	}
}

static void startPopoverMonitorsOnMain(void) {
	stopPopoverMonitorsOnMain();
	gGlobalClickMonitor = [NSEvent addGlobalMonitorForEventsMatchingMask:(NSEventMaskLeftMouseDown | NSEventMaskRightMouseDown) handler:^(NSEvent *event) {
		(void)event;
		if (!gPopover || !gPopover.isShown || gMenuOpen) {
			return;
		}
		NSPoint loc = [NSEvent mouseLocation];
		NSWindow *popWin = gPopover.contentViewController.view.window;
		if (popWin && NSPointInRect(loc, popWin.frame)) {
			return;
		}
		NSWindow *btnWin = gStatusItem.button.window;
		if (btnWin && NSPointInRect(loc, btnWin.frame)) {
			return;
		}
		closePopoverOnMain();
	}];
	gLocalKeyMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *event) {
		if (event.keyCode == 53 && gPopover && gPopover.isShown) {
			closePopoverOnMain();
			return nil;
		}
		return event;
	}];
}

static void showPopoverOnMain(void) {
	if (!gStatusItem || !gStatusItem.button || !gPopover) {
		return;
	}
	if (!gPopover.isShown) {
		[NSApp activateIgnoringOtherApps:YES];
		[gPopover showRelativeToRect:gStatusItem.button.bounds ofView:gStatusItem.button preferredEdge:NSRectEdgeMinY];
		NSWindow *popWin = gPopover.contentViewController.view.window;
		if (popWin) {
			[popWin makeKeyAndOrderFront:nil];
		}
		startPopoverMonitorsOnMain();
	}
}

static void togglePopoverOnMain(void) {
	if (!gPopover) {
		return;
	}
	if (gPopover.isShown) {
		closePopoverOnMain();
	} else {
		showPopoverOnMain();
	}
}

static void rebuildContextMenu(BOOL autostartChecked) {
	if (!gMenu || !gTarget || gMenuOpen) {
		return;
	}
	NSInteger nextState = autostartChecked ? 1 : 0;
	if (gLastAutostartState == nextState && gMenu.numberOfItems > 0) {
		return;
	}
	gLastAutostartState = nextState;
	[gMenu removeAllItems];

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

	NSMenuItem *updateItem = [[NSMenuItem alloc] initWithTitle:@"检查更新" action:@selector(onMenuItem:) keyEquivalent:@""];
	updateItem.target = gTarget;
	updateItem.tag = MAC_CMD_CHECK_UPDATE;
	[gMenu addItem:updateItem];

	[gMenu addItem:[NSMenuItem separatorItem]];

	NSMenuItem *quitItem = [[NSMenuItem alloc] initWithTitle:@"退出 Agent Quota" action:@selector(onMenuItem:) keyEquivalent:@"q"];
	quitItem.target = gTarget;
	quitItem.tag = MAC_CMD_QUIT;
	[gMenu addItem:quitItem];
}

@implementation AQMenuTarget

- (void)onStatusBarClick:(id)sender {
	(void)sender;
	NSEvent *ev = [NSApp currentEvent];
	BOOL isRight = (ev && (ev.type == NSEventTypeRightMouseUp || (ev.modifierFlags & NSEventModifierFlagControl)));
	if (isRight) {
		closePopoverOnMain();
		if (gStatusItem && gStatusItem.button && gMenu) {
			[gMenu popUpMenuPositioningItem:nil atLocation:NSMakePoint(0, gStatusItem.button.bounds.size.height + 4.0) inView:gStatusItem.button];
		}
		return;
	}
	togglePopoverOnMain();
}

- (void)onMenuItem:(id)sender {
	NSMenuItem *item = (NSMenuItem *)sender;
	int cmd = (int)item.tag;
	dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
		goMacTrayOnAction(cmd);
	});
}

@end

@interface AQAppDelegate : NSObject <NSApplicationDelegate, NSPopoverDelegate, NSMenuDelegate>
@end

@implementation AQAppDelegate

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
	(void)notification;
	@autoreleasepool {
		gTarget = [[AQMenuTarget alloc] init];
		gMenu = [[NSMenu alloc] initWithTitle:@"Agent Quota"];
		[gMenu setAutoenablesItems:NO];
		gMenu.delegate = self;
		rebuildContextMenu(NO);

		gPopoverVC = [[AQPopoverViewController alloc] init];
		gPopover = [[NSPopover alloc] init];
		gPopover.contentViewController = gPopoverVC;
		gPopover.behavior = NSPopoverBehaviorTransient;
		gPopover.animates = YES;
		gPopover.delegate = self;
		gPopover.contentSize = NSMakeSize(kPopoverWidth, kPopoverMinHeight);

		gStatusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
		if (gStatusItem.button) {
			gStatusItem.button.toolTip = @"Agent Quota（左键查看配额，右键菜单）";
			gStatusItem.button.target = gTarget;
			gStatusItem.button.action = @selector(onStatusBarClick:);
			[gStatusItem.button sendActionOn:(NSEventMaskLeftMouseUp | NSEventMaskRightMouseUp)];
		}

		dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
			goMacTrayOnReady();
		});

		// Automatically reveal the popover shortly after launch so double-clicking AgentQuota.app
		// gives immediate, unmistakable visual feedback pointing directly to the menu-bar icon.
		dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(380 * NSEC_PER_MSEC)), dispatch_get_main_queue(), ^{
			showPopoverOnMain();
		});
	}
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)flag {
	(void)sender;
	(void)flag;
	showPopoverOnMain();
	return NO;
}

- (void)applicationDidResignActive:(NSNotification *)notification {
	(void)notification;
	if (!gMenuOpen) {
		closePopoverOnMain();
	}
}

- (void)menuWillOpen:(NSMenu *)menu {
	(void)menu;
	gMenuOpen = YES;
}

- (void)menuDidClose:(NSMenu *)menu {
	(void)menu;
	gMenuOpen = NO;
}

- (void)popoverDidClose:(NSNotification *)notification {
	(void)notification;
	stopPopoverMonitorsOnMain();
	dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
		goMacTrayOnAction(MAC_CMD_POPOVER_CLOSE);
	});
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

void macTraySetPopoverJSON(const char *jsonState, int autostartChecked) {
	char *jsonCopy = jsonState ? strdup(jsonState) : strdup("{}");

	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			rebuildContextMenu(autostartChecked != 0);
			if (gPopoverVC && gPopover) {
				// Ensure view is loaded before updating canvas.
				(void)gPopoverVC.view;
				NSData *data = [NSData dataWithBytes:jsonCopy length:strlen(jsonCopy)];
				id parsed = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
				if ([parsed isKindOfClass:[NSDictionary class]]) {
					gPopoverVC.contentCanvas.state = (NSDictionary *)parsed;
					CGFloat prefH = [gPopoverVC.contentCanvas preferredHeight];
					CGFloat popH = fmin(kPopoverMaxHeight, fmax(kPopoverMinHeight, prefH));
					gPopoverVC.contentCanvas.frame = NSMakeRect(0, 0, kPopoverWidth, fmax(popH, prefH));
					if (fabs(gPopover.contentSize.height - popH) > 0.5 || fabs(gPopover.contentSize.width - kPopoverWidth) > 0.5) {
						gPopover.contentSize = NSMakeSize(kPopoverWidth, popH);
					}
					[gPopoverVC.contentCanvas setNeedsDisplay:YES];
				}
			}
			free(jsonCopy);
		}
	});
}

void macTrayShowPopover(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			showPopoverOnMain();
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

void macTrayShowUpdateAlert(const char *title, const char *body, const char *openURL) {
	char *titleCopy = title ? strdup(title) : strdup("Agent Quota");
	char *bodyCopy = body ? strdup(body) : strdup("");
	char *urlCopy = openURL ? strdup(openURL) : NULL;

	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			[NSApp activateIgnoringOtherApps:YES];
			NSAlert *alert = [[NSAlert alloc] init];
			alert.alertStyle = NSAlertStyleInformational;
			alert.messageText = [NSString stringWithUTF8String:titleCopy ? titleCopy : "Agent Quota"] ?: @"Agent Quota";
			alert.informativeText = [NSString stringWithUTF8String:bodyCopy ? bodyCopy : ""] ?: @"";
			if (urlCopy && strlen(urlCopy) > 0) {
				[alert addButtonWithTitle:@"打开下载页"];
				[alert addButtonWithTitle:@"稍后"];
				NSModalResponse resp = [alert runModal];
				if (resp == NSAlertFirstButtonReturn) {
					NSString *urlStr = [NSString stringWithUTF8String:urlCopy];
					NSURL *u = urlStr ? [NSURL URLWithString:urlStr] : nil;
					if (u) {
						[[NSWorkspace sharedWorkspace] openURL:u];
					}
				}
			} else {
				[alert addButtonWithTitle:@"好"];
				[alert runModal];
			}
			free(titleCopy);
			free(bodyCopy);
			if (urlCopy) {
				free(urlCopy);
			}
		}
	});
}

void macTrayQuit(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			closePopoverOnMain();
			if (gStatusItem) {
				[[NSStatusBar systemStatusBar] removeStatusItem:gStatusItem];
				gStatusItem = nil;
			}
			[NSApp terminate:nil];
		}
	});
}
