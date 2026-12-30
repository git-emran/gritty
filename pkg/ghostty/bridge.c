#include "bridge.h"

#include <stdlib.h>
#include <string.h>

struct gritty_term {
  GhosttyTerminal terminal;
  GhosttyRenderState render;
  GhosttyRenderStateRowIterator rows;
  GhosttyRenderStateRowCells cells;
  GhosttyKeyEncoder keys;
  GhosttyKeyEvent key_event;
  GhosttyMouseEncoder mouse;
  GhosttyMouseEvent mouse_event;
  uintptr_t host_id;
  uint16_t cols;
  uint16_t rows_n;
};

static GhosttyColorRgb resolve_style_color(GhosttyStyleColor color, GhosttyColorRgb fallback,
                                           const GhosttyRenderStateColors *colors) {
  switch (color.tag) {
    case GHOSTTY_STYLE_COLOR_RGB:
      return color.value.rgb;
    case GHOSTTY_STYLE_COLOR_PALETTE:
      return colors->palette[color.value.palette];
    default:
      return fallback;
  }
}

static void on_write_pty(GhosttyTerminal terminal, void *userdata, const uint8_t *data, size_t len) {
  (void)terminal;
  gritty_term *t = (gritty_term *)userdata;
  if (t != NULL) {
    gritty_host_write_pty(t->host_id, (uint8_t *)data, len);
  }
}

static void on_bell(GhosttyTerminal terminal, void *userdata) {
  (void)terminal;
  gritty_term *t = (gritty_term *)userdata;
  if (t != NULL) {
    gritty_host_bell(t->host_id);
  }
}

static void on_title(GhosttyTerminal terminal, void *userdata) {
  gritty_term *t = (gritty_term *)userdata;
  if (t == NULL) {
    return;
  }
  GhosttyString title = {0};
  if (ghostty_terminal_get(terminal, GHOSTTY_TERMINAL_DATA_TITLE, &title) == GHOSTTY_SUCCESS) {
    gritty_host_title(t->host_id, (uint8_t *)title.ptr, title.len);
  }
}

static void on_clipboard_write(GhosttyTerminal terminal, void *userdata,
                               const GhosttyClipboardWrite *write) {
  (void)terminal;
  gritty_term *t = (gritty_term *)userdata;
  if (t != NULL && write != NULL) {
    for (size_t i = 0; i < write->contents_len; i++) {
      const GhosttyClipboardContent *c = &write->contents[i];
      if (c->mime.len >= 10 && memcmp(c->mime.ptr, "text/plain", 10) == 0) {
        gritty_host_clipboard_write(t->host_id, (uint8_t *)c->data.ptr, c->data.len);
        break;
      }
      if (i == 0 && c->data.len > 0) {
        gritty_host_clipboard_write(t->host_id, (uint8_t *)c->data.ptr, c->data.len);
      }
    }
  }
  if (write != NULL && write->reply != NULL) {
    GhosttyClipboardWriteReply reply = GHOSTTY_INIT_SIZED(GhosttyClipboardWriteReply);
    reply.result = GHOSTTY_CLIPBOARD_WRITE_RESULT_SUCCESS;
    write->reply(write, &reply);
  }
}

static void on_clipboard_read(GhosttyTerminal terminal, void *userdata,
                              const GhosttyClipboardRead *read) {
  (void)terminal;
  gritty_term *t = (gritty_term *)userdata;
  uint8_t buf[65536];
  size_t n = 0;
  if (t != NULL) {
    n = gritty_host_clipboard_read(t->host_id, buf, sizeof(buf));
  }
  GhosttyClipboardContent content = {
      .mime = {.ptr = (const uint8_t *)"text/plain", .len = 10},
      .data = {.ptr = buf, .len = n},
  };
  GhosttyClipboardReadReply reply = GHOSTTY_INIT_SIZED(GhosttyClipboardReadReply);
  reply.result = GHOSTTY_CLIPBOARD_READ_RESULT_SUCCESS;
  reply.contents = &content;
  reply.contents_len = n > 0 ? 1 : 0;
  if (read != NULL && read->reply != NULL) {
    read->reply(read, &reply);
  }
}

static GhosttyString on_xtversion(GhosttyTerminal terminal, void *userdata) {
  (void)terminal;
  (void)userdata;
  static const uint8_t version[] = "gritty";
  GhosttyString s = {.ptr = version, .len = sizeof(version) - 1};
  return s;
}

typedef struct {
  const uint8_t *ptr;
  size_t len;
} paste_src;

static bool paste_read(void *userdata, GhosttyString mime, GhosttyWriter writer) {
  (void)mime;
  paste_src *src = (paste_src *)userdata;
  if (src == NULL || src->len == 0) {
    return true;
  }
  return writer.write(writer.userdata, src->ptr, src->len);
}

gritty_term *gritty_term_new(uint16_t cols, uint16_t rows, uintptr_t host_id) {
  gritty_term *t = calloc(1, sizeof(*t));
  if (t == NULL) {
    return NULL;
  }
  t->host_id = host_id;
  t->cols = cols;
  t->rows_n = rows;
  if (ghostty_terminal_new(NULL, &t->terminal, cols, rows) != GHOSTTY_SUCCESS) {
    free(t);
    return NULL;
  }
  if (ghostty_render_state_new(NULL, &t->render) != GHOSTTY_SUCCESS ||
      ghostty_render_state_row_iterator_new(NULL, &t->rows) != GHOSTTY_SUCCESS ||
      ghostty_render_state_row_cells_new(NULL, &t->cells) != GHOSTTY_SUCCESS ||
      ghostty_key_encoder_new(NULL, &t->keys) != GHOSTTY_SUCCESS ||
      ghostty_key_event_new(NULL, &t->key_event) != GHOSTTY_SUCCESS ||
      ghostty_mouse_encoder_new(NULL, &t->mouse) != GHOSTTY_SUCCESS ||
      ghostty_mouse_event_new(NULL, &t->mouse_event) != GHOSTTY_SUCCESS) {
    gritty_term_free(t);
    return NULL;
  }

  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_USERDATA, t);
  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_WRITE_PTY, (const void *)on_write_pty);
  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_BELL, (const void *)on_bell);
  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_TITLE_CHANGED, (const void *)on_title);
  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_CLIPBOARD_WRITE, (const void *)on_clipboard_write);
  /* OSC 52 clipboard reads stay disabled unless a future permission prompt is added. */
  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_XTVERSION, (const void *)on_xtversion);

  size_t lines = 10000;
  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_SCROLLBACK_MAX_LINES, &lines);
  bool pull = true;
  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_RESIZE_PULL_SCROLLBACK, &pull);

  bool track = true;
  ghostty_mouse_encoder_set(t->mouse, GHOSTTY_MOUSE_ENCODER_OPT_TRACK_LAST_CELL, &track);
  return t;
}

void gritty_term_free(gritty_term *t) {
  if (t == NULL) {
    return;
  }
  if (t->mouse_event) ghostty_mouse_event_free(t->mouse_event);
  if (t->mouse) ghostty_mouse_encoder_free(t->mouse);
  if (t->key_event) ghostty_key_event_free(t->key_event);
  if (t->keys) ghostty_key_encoder_free(t->keys);
  if (t->cells) ghostty_render_state_row_cells_free(t->cells);
  if (t->rows) ghostty_render_state_row_iterator_free(t->rows);
  if (t->render) ghostty_render_state_free(t->render);
  if (t->terminal) ghostty_terminal_free(t->terminal);
  free(t);
}

int gritty_term_write(gritty_term *t, const uint8_t *data, size_t len) {
  if (t == NULL) return -1;
  ghostty_terminal_vt_write(t->terminal, data, len);
  return 0;
}

int gritty_term_resize(gritty_term *t, uint16_t cols, uint16_t rows, uint32_t cell_w, uint32_t cell_h) {
  if (t == NULL) return -1;
  if (ghostty_terminal_resize(t->terminal, cols, rows, cell_w, cell_h) != GHOSTTY_SUCCESS) {
    return -1;
  }
  t->cols = cols;
  t->rows_n = rows;
  return 0;
}

int gritty_term_scroll_delta(gritty_term *t, intptr_t delta) {
  if (t == NULL) return -1;
  GhosttyTerminalScrollViewport b = {
      .tag = GHOSTTY_TERMINAL_SCROLL_VIEWPORT_DELTA,
      .value = {.delta = delta},
  };
  return ghostty_terminal_scroll_viewport(t->terminal, b) == GHOSTTY_SUCCESS ? 0 : -1;
}

int gritty_term_scroll_top(gritty_term *t) {
  if (t == NULL) return -1;
  GhosttyTerminalScrollViewport b = {.tag = GHOSTTY_TERMINAL_SCROLL_VIEWPORT_TOP};
  return ghostty_terminal_scroll_viewport(t->terminal, b) == GHOSTTY_SUCCESS ? 0 : -1;
}

int gritty_term_scroll_bottom(gritty_term *t) {
  if (t == NULL) return -1;
  GhosttyTerminalScrollViewport b = {.tag = GHOSTTY_TERMINAL_SCROLL_VIEWPORT_BOTTOM};
  return ghostty_terminal_scroll_viewport(t->terminal, b) == GHOSTTY_SUCCESS ? 0 : -1;
}

int gritty_term_set_scrollback_lines(gritty_term *t, size_t lines) {
  if (t == NULL) return -1;
  return ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_SCROLLBACK_MAX_LINES, &lines) == GHOSTTY_SUCCESS ? 0 : -1;
}

int gritty_term_set_colors(gritty_term *t,
                           uint8_t fg_r, uint8_t fg_g, uint8_t fg_b,
                           uint8_t bg_r, uint8_t bg_g, uint8_t bg_b,
                           uint8_t cur_r, uint8_t cur_g, uint8_t cur_b) {
  if (t == NULL) return -1;
  GhosttyColorRgb fg = {fg_r, fg_g, fg_b};
  GhosttyColorRgb bg = {bg_r, bg_g, bg_b};
  GhosttyColorRgb cur = {cur_r, cur_g, cur_b};
  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_COLOR_FOREGROUND, &fg);
  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_COLOR_BACKGROUND, &bg);
  ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_COLOR_CURSOR, &cur);
  return 0;
}

int gritty_term_set_palette16(gritty_term *t, const uint8_t *rgb48) {
  if (t == NULL || rgb48 == NULL) return -1;
  GhosttyColorRgb pal[256];
  if (ghostty_terminal_get(t->terminal, GHOSTTY_TERMINAL_DATA_COLOR_PALETTE, pal) != GHOSTTY_SUCCESS) {
    memset(pal, 0, sizeof(pal));
  }
  for (int i = 0; i < 16; i++) {
    pal[i].r = rgb48[i * 3];
    pal[i].g = rgb48[i * 3 + 1];
    pal[i].b = rgb48[i * 3 + 2];
  }
  return ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_COLOR_PALETTE, pal) == GHOSTTY_SUCCESS ? 0 : -1;
}

int gritty_term_size(gritty_term *t, uint16_t *cols, uint16_t *rows) {
  if (t == NULL || cols == NULL || rows == NULL) return -1;
  if (ghostty_terminal_get(t->terminal, GHOSTTY_TERMINAL_DATA_COLS, cols) != GHOSTTY_SUCCESS) return -1;
  if (ghostty_terminal_get(t->terminal, GHOSTTY_TERMINAL_DATA_ROWS, rows) != GHOSTTY_SUCCESS) return -1;
  return 0;
}

int gritty_term_snapshot(gritty_term *t, gritty_frame *frame, size_t cell_cap, size_t row_cap) {
  if (t == NULL || frame == NULL || frame->cells == NULL) return -1;
  if (ghostty_render_state_update(t->render, t->terminal) != GHOSTTY_SUCCESS) {
    return -1;
  }

  GhosttyRenderStateDirty dirty = GHOSTTY_RENDER_STATE_DIRTY_FULL;
  ghostty_render_state_get(t->render, GHOSTTY_RENDER_STATE_DATA_DIRTY, &dirty);
  frame->dirty = (uint8_t)dirty;

  GhosttyRenderStateColors colors = GHOSTTY_INIT_SIZED(GhosttyRenderStateColors);
  ghostty_render_state_get(t->render, GHOSTTY_RENDER_STATE_DATA_COLORS, &colors);
  frame->fg_r = colors.foreground.r;
  frame->fg_g = colors.foreground.g;
  frame->fg_b = colors.foreground.b;
  frame->bg_r = colors.background.r;
  frame->bg_g = colors.background.g;
  frame->bg_b = colors.background.b;

  GhosttyRenderStateCursor cursor = GHOSTTY_INIT_SIZED(GhosttyRenderStateCursor);
  ghostty_render_state_get(t->render, GHOSTTY_RENDER_STATE_DATA_CURSOR, &cursor);
  frame->cursor_visible = cursor.visible ? 1 : 0;
  frame->cursor_in_view = cursor.viewport_has_value ? 1 : 0;
  frame->cursor_x = cursor.viewport_x;
  frame->cursor_y = cursor.viewport_y;
  frame->cursor_style = (uint8_t)cursor.visual_style;

  uint16_t cols = 0, rows = 0;
  ghostty_render_state_get(t->render, GHOSTTY_RENDER_STATE_DATA_COLS, &cols);
  ghostty_render_state_get(t->render, GHOSTTY_RENDER_STATE_DATA_ROWS, &rows);
  frame->cols = cols;
  frame->rows = rows;
  if (cell_cap < (size_t)cols * (size_t)rows || row_cap < (size_t)rows) {
    return 1;
  }

  if (frame->dirty_rows != NULL) {
    memset(frame->dirty_rows, dirty == GHOSTTY_RENDER_STATE_DIRTY_FULL ? 1 : 0, rows);
  }

  if (ghostty_render_state_get(t->render, GHOSTTY_RENDER_STATE_DATA_ROW_ITERATOR, &t->rows) != GHOSTTY_SUCCESS) {
    return -1;
  }

  uint16_t y = 0;
  while (ghostty_render_state_row_iterator_next(t->rows)) {
    if (ghostty_render_state_row_get(t->rows, GHOSTTY_RENDER_STATE_ROW_DATA_CELLS, &t->cells) != GHOSTTY_SUCCESS) {
      continue;
    }
    bool row_dirty = dirty != GHOSTTY_RENDER_STATE_DIRTY_FALSE;
    ghostty_render_state_row_get(t->rows, GHOSTTY_RENDER_STATE_ROW_DATA_DIRTY, &row_dirty);
    if (frame->dirty_rows != NULL && y < rows) {
      frame->dirty_rows[y] = (dirty == GHOSTTY_RENDER_STATE_DIRTY_FULL || row_dirty) ? 1 : 0;
    }

    uint16_t x = 0;
    while (ghostty_render_state_row_cells_next(t->cells) && x < cols) {
      gritty_cell *cell = &frame->cells[(size_t)y * cols + x];
      memset(cell, 0, sizeof(*cell));
      cell->width = 1;

      GhosttyCell raw = 0;
      if (ghostty_render_state_row_cells_get(t->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_RAW, &raw) == GHOSTTY_SUCCESS) {
        GhosttyCellWide wide = GHOSTTY_CELL_WIDE_NARROW;
        ghostty_cell_get(raw, GHOSTTY_CELL_DATA_WIDE, &wide);
        if (wide == GHOSTTY_CELL_WIDE_WIDE) {
          cell->width = 2;
        } else if (wide == GHOSTTY_CELL_WIDE_SPACER_TAIL || wide == GHOSTTY_CELL_WIDE_SPACER_HEAD) {
          cell->wide_tail = 1;
          cell->width = 1;
        }
        bool hyper = false;
        ghostty_cell_get(raw, GHOSTTY_CELL_DATA_HAS_HYPERLINK, &hyper);
        cell->hyperlink = hyper ? 1 : 0;
      }

      GhosttyStyle style;
      ghostty_style_default(&style);
      ghostty_render_state_row_cells_get(t->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_STYLE, &style);
      if (style.flags & GHOSTTY_STYLE_FLAG_BOLD) cell->flags |= GRITTY_CELL_BOLD;
      if (style.flags & GHOSTTY_STYLE_FLAG_ITALIC) cell->flags |= GRITTY_CELL_ITALIC;
      if (GHOSTTY_STYLE_UNDERLINE(style) != 0) cell->flags |= GRITTY_CELL_UNDERLINE;
      if (style.flags & GHOSTTY_STYLE_FLAG_INVERSE) cell->flags |= GRITTY_CELL_INVERSE;
      if (style.flags & GHOSTTY_STYLE_FLAG_FAINT) cell->flags |= GRITTY_CELL_FAINT;
      if (style.flags & GHOSTTY_STYLE_FLAG_STRIKETHROUGH) cell->flags |= GRITTY_CELL_STRIKE;
      if (style.flags & GHOSTTY_STYLE_FLAG_INVISIBLE) cell->flags |= GRITTY_CELL_INVISIBLE;

      GhosttyColorRgb fg = colors.foreground;
      GhosttyColorRgb bg = colors.background;
      GhosttyColorRgb got;
      if (ghostty_render_state_row_cells_get(t->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_FG_COLOR, &got) == GHOSTTY_SUCCESS) {
        fg = got;
      } else {
        fg = resolve_style_color(style.fg_color, colors.foreground, &colors);
      }
      if (ghostty_render_state_row_cells_get(t->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_BG_COLOR, &got) == GHOSTTY_SUCCESS) {
        bg = got;
      } else {
        bg = resolve_style_color(style.bg_color, colors.background, &colors);
      }
      if (cell->flags & GRITTY_CELL_INVERSE) {
        GhosttyColorRgb tmp = fg;
        fg = bg;
        bg = tmp;
      }
      cell->fg_r = fg.r; cell->fg_g = fg.g; cell->fg_b = fg.b;
      cell->bg_r = bg.r; cell->bg_g = bg.g; cell->bg_b = bg.b;

      bool selected = false;
      ghostty_render_state_row_cells_get(t->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_SELECTED, &selected);
      cell->selected = selected ? 1 : 0;

      GhosttyBuffer utf8 = {.ptr = cell->utf8, .cap = sizeof(cell->utf8)};
      GhosttyResult ur = ghostty_render_state_row_cells_get(
          t->cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_GRAPHEMES_UTF8, &utf8);
      if (ur == GHOSTTY_SUCCESS) {
        cell->utf8_len = (uint8_t)(utf8.len > sizeof(cell->utf8) ? sizeof(cell->utf8) : utf8.len);
      }
      x++;
    }
    y++;
    if (y >= rows) break;
  }

  ghostty_render_state_clean(t->render);
  return 0;
}

static int format_alloc(gritty_term *t, const GhosttySelection *sel, uint8_t **out, size_t *out_len) {
  GhosttyFormatter formatter;
  if (ghostty_formatter_terminal_new(NULL, &formatter, t->terminal) != GHOSTTY_SUCCESS) {
    return -1;
  }
  GhosttyFormatterFormat emit = GHOSTTY_FORMATTER_FORMAT_PLAIN;
  ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_EMIT, &emit);
  bool trim = true;
  ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_TRIM, &trim);
  if (sel != NULL) {
    ghostty_formatter_set(formatter, GHOSTTY_FORMATTER_OPT_SELECTION, sel);
  }
  GhosttyResult r = ghostty_formatter_format_alloc(formatter, NULL, out, out_len);
  ghostty_formatter_free(formatter);
  return r == GHOSTTY_SUCCESS ? 0 : -1;
}

int gritty_term_plain(gritty_term *t, uint8_t **out, size_t *out_len) {
  if (t == NULL) return -1;
  return format_alloc(t, NULL, out, out_len);
}

void gritty_bytes_free(uint8_t *ptr, size_t len) {
  if (ptr != NULL) {
    ghostty_free(NULL, ptr, len);
  }
}

void gritty_malloc_free(void *ptr) {
  free(ptr);
}

int gritty_term_hyperlink(gritty_term *t, uint16_t x, uint16_t y, uint8_t **out, size_t *out_len) {
  if (t == NULL || out == NULL || out_len == NULL) return -1;
  *out = NULL;
  *out_len = 0;
  GhosttyPoint pt = {
      .tag = GHOSTTY_POINT_TAG_VIEWPORT,
      .value = {.coordinate = {.x = x, .y = y}},
  };
  GhosttyGridRef ref = {0};
  if (ghostty_terminal_grid_ref(t->terminal, pt, &ref) != GHOSTTY_SUCCESS) {
    return -1;
  }
  size_t len = 0;
  GhosttyResult r = ghostty_grid_ref_hyperlink_uri(&ref, NULL, 0, &len);
  if (r == GHOSTTY_SUCCESS && len == 0) {
    return 0;
  }
  if (r != GHOSTTY_OUT_OF_SPACE || len == 0) {
    return 0;
  }
  uint8_t *buf = malloc(len);
  if (buf == NULL) return -1;
  if (ghostty_grid_ref_hyperlink_uri(&ref, buf, len, &len) != GHOSTTY_SUCCESS) {
    free(buf);
    return -1;
  }
  *out = buf;
  *out_len = len;
  return 0;
}

int gritty_term_selection_text(gritty_term *t, uint8_t **out, size_t *out_len) {
  if (t == NULL) return -1;
  GhosttySelection sel = {0};
  GhosttyResult r = ghostty_terminal_get(t->terminal, GHOSTTY_TERMINAL_DATA_SELECTION, &sel);
  if (r != GHOSTTY_SUCCESS) {
    *out = NULL;
    *out_len = 0;
    return 0;
  }
  return format_alloc(t, &sel, out, out_len);
}

int gritty_term_select_range(gritty_term *t, uint16_t x0, uint16_t y0, uint16_t x1, uint16_t y1) {
  if (t == NULL) return -1;
  GhosttyPoint a = {.tag = GHOSTTY_POINT_TAG_VIEWPORT, .value = {.coordinate = {.x = x0, .y = y0}}};
  GhosttyPoint b = {.tag = GHOSTTY_POINT_TAG_VIEWPORT, .value = {.coordinate = {.x = x1, .y = y1}}};
  GhosttySelection sel = {0};
  if (ghostty_terminal_grid_ref(t->terminal, a, &sel.start) != GHOSTTY_SUCCESS) return -1;
  if (ghostty_terminal_grid_ref(t->terminal, b, &sel.end) != GHOSTTY_SUCCESS) return -1;
  return ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_SELECTION, &sel) == GHOSTTY_SUCCESS ? 0 : -1;
}

int gritty_term_clear_selection(gritty_term *t) {
  if (t == NULL) return -1;
  return ghostty_terminal_set(t->terminal, GHOSTTY_TERMINAL_OPT_SELECTION, NULL) == GHOSTTY_SUCCESS ? 0 : -1;
}

int gritty_term_mouse_tracking(gritty_term *t) {
  bool v = false;
  if (t == NULL) return 0;
  ghostty_terminal_get(t->terminal, GHOSTTY_TERMINAL_DATA_MOUSE_TRACKING, &v);
  return v ? 1 : 0;
}

int gritty_term_alt_screen(gritty_term *t) {
  GhosttyTerminalScreen s = GHOSTTY_TERMINAL_SCREEN_PRIMARY;
  if (t == NULL) return 0;
  ghostty_terminal_get(t->terminal, GHOSTTY_TERMINAL_DATA_ACTIVE_SCREEN, &s);
  return s == GHOSTTY_TERMINAL_SCREEN_ALTERNATE ? 1 : 0;
}

int gritty_term_viewport_active(gritty_term *t) {
  bool v = true;
  if (t == NULL) return 1;
  ghostty_terminal_get(t->terminal, GHOSTTY_TERMINAL_DATA_VIEWPORT_ACTIVE, &v);
  return v ? 1 : 0;
}

int gritty_term_encode_key(gritty_term *t, int key, int mods, const uint8_t *utf8, size_t utf8_len,
                           uint32_t unshifted, uint8_t *buf, size_t buf_len, size_t *out_written) {
  if (t == NULL || out_written == NULL) return -1;
  ghostty_key_encoder_set_from_terminal(t->keys, t->terminal);
  ghostty_key_event_set_action(t->key_event, GHOSTTY_KEY_ACTION_PRESS);
  ghostty_key_event_set_key(t->key_event, (GhosttyKey)key);
  ghostty_key_event_set_mods(t->key_event, (GhosttyMods)mods);
  ghostty_key_event_set_unshifted_codepoint(t->key_event, unshifted);
  GhosttyString text = {.ptr = utf8, .len = utf8_len};
  ghostty_key_event_set_utf8(t->key_event, text);
  GhosttyResult r = ghostty_key_encoder_encode(t->keys, t->key_event, buf, buf_len, out_written);
  return r == GHOSTTY_SUCCESS ? 0 : -1;
}

int gritty_term_encode_mouse(gritty_term *t, int action, int button, int mods,
                             float x, float y, uint32_t screen_w, uint32_t screen_h,
                             uint32_t cell_w, uint32_t cell_h, uint32_t pad_x, uint32_t pad_y,
                             int any_button, uint8_t *buf, size_t buf_len, size_t *out_written) {
  if (t == NULL || out_written == NULL) return -1;
  ghostty_mouse_encoder_set_from_terminal(t->mouse, t->terminal);
  GhosttyMouseEncoderSize size = GHOSTTY_INIT_SIZED(GhosttyMouseEncoderSize);
  size.screen_width = screen_w;
  size.screen_height = screen_h;
  size.cell_width = cell_w ? cell_w : 1;
  size.cell_height = cell_h ? cell_h : 1;
  size.padding_left = pad_x;
  size.padding_right = pad_x;
  size.padding_top = pad_y;
  size.padding_bottom = pad_y;
  ghostty_mouse_encoder_set(t->mouse, GHOSTTY_MOUSE_ENCODER_OPT_SIZE, &size);
  bool pressed = any_button != 0;
  ghostty_mouse_encoder_set(t->mouse, GHOSTTY_MOUSE_ENCODER_OPT_ANY_BUTTON_PRESSED, &pressed);

  ghostty_mouse_event_set_action(t->mouse_event, (GhosttyMouseAction)action);
  if (button > 0) {
    ghostty_mouse_event_set_button(t->mouse_event, (GhosttyMouseButton)button);
  } else {
    ghostty_mouse_event_clear_button(t->mouse_event);
  }
  ghostty_mouse_event_set_mods(t->mouse_event, (GhosttyMods)mods);
  GhosttyMousePosition pos = {.x = x, .y = y};
  ghostty_mouse_event_set_position(t->mouse_event, pos);
  GhosttyResult r = ghostty_mouse_encoder_encode(t->mouse, t->mouse_event, buf, buf_len, out_written);
  return r == GHOSTTY_SUCCESS ? 0 : -1;
}

int gritty_term_paste(gritty_term *t, const char *text, size_t len, int allow_unsafe) {
  if (t == NULL || text == NULL) return -1;
  paste_src src = {.ptr = (const uint8_t *)text, .len = len};
  GhosttyString mime = {.ptr = (const uint8_t *)"text/plain", .len = 10};
  GhosttyPaste paste = GHOSTTY_INIT_SIZED(GhosttyPaste);
  paste.location = GHOSTTY_CLIPBOARD_LOCATION_STANDARD;
  paste.source = GHOSTTY_PASTE_SOURCE_CLIPBOARD;
  paste.mimes = &mime;
  paste.mimes_len = 1;
  paste.reader.read = paste_read;
  paste.reader.userdata = &src;
  paste.allow_unsafe = allow_unsafe != 0;
  bool pasted = false;
  GhosttyResult r = ghostty_terminal_paste(t->terminal, &paste, &pasted);
  if (r == GHOSTTY_REJECTED) return 1;
  return r == GHOSTTY_SUCCESS ? 0 : -1;
}

void gritty_term_compress(gritty_term *t) {
  if (t == NULL) return;
  GhosttyTerminalCompressionResult result;
  ghostty_terminal_compress(t->terminal, GHOSTTY_TERMINAL_COMPRESSION_MODE_INCREMENTAL, &result);
}

uint64_t gritty_term_memory_bytes(gritty_term *t) {
  if (t == NULL) return 0;
  GhosttyTerminalMemoryUsage usage = GHOSTTY_INIT_SIZED(GhosttyTerminalMemoryUsage);
  if (ghostty_terminal_get(t->terminal, GHOSTTY_TERMINAL_DATA_MEMORY_USAGE, &usage) != GHOSTTY_SUCCESS) {
    return 0;
  }
  return usage.primary_resident_bytes + usage.alternate_resident_bytes;
}
