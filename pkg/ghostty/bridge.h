#ifndef GRITTY_GHOSTTY_BRIDGE_H
#define GRITTY_GHOSTTY_BRIDGE_H

#include <ghostty/vt.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

enum {
  GRITTY_CELL_BOLD = 1u << 0,
  GRITTY_CELL_ITALIC = 1u << 1,
  GRITTY_CELL_UNDERLINE = 1u << 2,
  GRITTY_CELL_INVERSE = 1u << 3,
  GRITTY_CELL_FAINT = 1u << 4,
  GRITTY_CELL_STRIKE = 1u << 5,
  GRITTY_CELL_INVISIBLE = 1u << 6,
};

typedef struct {
  uint8_t utf8[64];
  uint8_t utf8_len;
  uint8_t width;
  uint8_t flags;
  uint8_t selected;
  uint8_t hyperlink;
  uint8_t wide_tail;
  uint8_t fg_r, fg_g, fg_b;
  uint8_t bg_r, bg_g, bg_b;
} gritty_cell;

typedef struct {
  uint16_t cols;
  uint16_t rows;
  uint16_t cursor_x;
  uint16_t cursor_y;
  uint8_t cursor_visible;
  uint8_t cursor_in_view;
  uint8_t cursor_style;
  uint8_t dirty;
  uint8_t fg_r, fg_g, fg_b;
  uint8_t bg_r, bg_g, bg_b;
  uint8_t *dirty_rows;
  gritty_cell *cells;
} gritty_frame;

typedef struct gritty_term gritty_term;

gritty_term *gritty_term_new(uint16_t cols, uint16_t rows, uintptr_t host_id);
void gritty_term_free(gritty_term *t);
int gritty_term_write(gritty_term *t, const uint8_t *data, size_t len);
int gritty_term_resize(gritty_term *t, uint16_t cols, uint16_t rows, uint32_t cell_w, uint32_t cell_h);
int gritty_term_scroll_delta(gritty_term *t, intptr_t delta);
int gritty_term_scroll_top(gritty_term *t);
int gritty_term_scroll_bottom(gritty_term *t);
int gritty_term_set_scrollback_lines(gritty_term *t, size_t lines);
int gritty_term_set_colors(gritty_term *t,
                           uint8_t fg_r, uint8_t fg_g, uint8_t fg_b,
                           uint8_t bg_r, uint8_t bg_g, uint8_t bg_b,
                           uint8_t cur_r, uint8_t cur_g, uint8_t cur_b);
int gritty_term_set_palette16(gritty_term *t, const uint8_t *rgb48);
int gritty_term_size(gritty_term *t, uint16_t *cols, uint16_t *rows);
int gritty_term_snapshot(gritty_term *t, gritty_frame *frame, size_t cell_cap, size_t row_cap);
int gritty_term_plain(gritty_term *t, uint8_t **out, size_t *out_len);
void gritty_bytes_free(uint8_t *ptr, size_t len);
void gritty_malloc_free(void *ptr);
int gritty_term_hyperlink(gritty_term *t, uint16_t x, uint16_t y, uint8_t **out, size_t *out_len);
int gritty_term_selection_text(gritty_term *t, uint8_t **out, size_t *out_len);
int gritty_term_select_range(gritty_term *t, uint16_t x0, uint16_t y0, uint16_t x1, uint16_t y1);
int gritty_term_clear_selection(gritty_term *t);
int gritty_term_mouse_tracking(gritty_term *t);
int gritty_term_alt_screen(gritty_term *t);
int gritty_term_viewport_active(gritty_term *t);
int gritty_term_encode_key(gritty_term *t, int key, int mods, const uint8_t *utf8, size_t utf8_len,
                           uint32_t unshifted, uint8_t *buf, size_t buf_len, size_t *out_written);
int gritty_term_encode_mouse(gritty_term *t, int action, int button, int mods,
                             float x, float y, uint32_t screen_w, uint32_t screen_h,
                             uint32_t cell_w, uint32_t cell_h, uint32_t pad_x, uint32_t pad_y,
                             int any_button, uint8_t *buf, size_t buf_len, size_t *out_written);
int gritty_term_paste(gritty_term *t, const char *text, size_t len, int allow_unsafe);
void gritty_term_compress(gritty_term *t);
uint64_t gritty_term_memory_bytes(gritty_term *t);

void gritty_host_write_pty(uintptr_t host_id, uint8_t *data, size_t len);
void gritty_host_bell(uintptr_t host_id);
void gritty_host_title(uintptr_t host_id, uint8_t *title, size_t len);
void gritty_host_clipboard_write(uintptr_t host_id, uint8_t *text, size_t len);
size_t gritty_host_clipboard_read(uintptr_t host_id, uint8_t *buf, size_t buf_len);

#ifdef __cplusplus
}
#endif

#endif
