#pragma once

#import <AppKit/AppKit.h>
#include <stdint.h>
#include <stdlib.h>

// A row of the menu bar, as nativemenu.go makes it (nmRow).
typedef struct {
	int kind;
	int role;
	const char *title;
	const char *key;
	unsigned long mods;
	unsigned char state;
} pz_nm_row;

// Keep these in step with nmKind and nmRole.
enum { PZ_ITEM, PZ_SEP, PZ_SUB, PZ_END };
enum {
	PZ_NONE, PZ_APP, PZ_WINDOW, PZ_HELP, PZ_SERVICES, PZ_HIDE, PZ_HIDE_OTHERS,
	PZ_SHOW_ALL, PZ_MINIMIZE, PZ_ZOOM, PZ_FULLSCREEN, PZ_BRING_ALL
};

void pz_nm_install(uint32_t gen, pz_nm_row *rows, int n);
void pz_nm_update(uint32_t gen, unsigned char *state, int n);
void pz_nm_reply_terminate(int ok);
void pz_nm_terminate(void);
int pz_nm_probe(pz_nm_row *rows, int n, const char *chars, unsigned long mods, char *out, int outLen);
