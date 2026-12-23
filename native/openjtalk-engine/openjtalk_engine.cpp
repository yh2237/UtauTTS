#include <cstddef>
#include <cstdio>
#include <cstring>
#include <string>
#include <vector>

// 各ヘッダは自前で extern "C" を切り替えるので、C++からはそのままincludeする。
#include "mecab.h"
#include "njd.h"
#include "text2mecab.h"
#include "mecab2njd.h"
#include "njd_set_accent_phrase.h"
#include "njd_set_accent_type.h"
#include "njd_set_digit.h"
#include "njd_set_long_vowel.h"
#include "njd_set_pronunciation.h"
#include "njd_set_unvoiced_vowel.h"

namespace {

Mecab g_mecab;
NJD g_njd;
bool g_initialized = false;
bool g_loaded = false;
char g_error[512];

void set_error(const char* message) {
  std::snprintf(g_error, sizeof(g_error), "%s", message);
}

const char* safe(const char* value) { return value != nullptr ? value : ""; }

void append_escaped(std::string& out, const char* value) {
  for (const char* p = safe(value); *p != '\0'; ++p) {
    switch (*p) {
      case '\\': out += "\\\\"; break;
      case '\t': out += "\\t"; break;
      case '\n': out += "\\n"; break;
      case '\r': out += "\\r"; break;
      default: out += *p; break;
    }
  }
}

void append_escaped_field(std::string& out, const char* value) {
  append_escaped(out, value);
  out += '\t';
}

std::string sanitize_utf8(const char* text) {
  std::string clean;
  if (text == nullptr) {
    return clean;
  }
  const unsigned char* data = reinterpret_cast<const unsigned char*>(text);
  const std::size_t len = std::strlen(text);
  clean.reserve(len);
  std::size_t i = 0;
  while (i < len) {
    const unsigned char c = data[i];
    if (c < 0x80) {
      clean.push_back(static_cast<char>(c));
      ++i;
      continue;
    }
    std::size_t width = 0;
    if ((c & 0xE0) == 0xC0 && c >= 0xC2) {
      width = 2;
    } else if ((c & 0xF0) == 0xE0) {
      width = 3;
    } else if ((c & 0xF8) == 0xF0 && c <= 0xF4) {
      width = 4;
    }
    if (width == 0 || i + width > len) {
      ++i;
      continue;
    }
    bool valid = true;
    for (std::size_t j = 1; j < width; ++j) {
      if ((data[i + j] & 0xC0) != 0x80) {
        valid = false;
        break;
      }
    }
    if (valid) {
      if (width == 3 && c == 0xE0 && data[i + 1] < 0xA0) valid = false;
      if (width == 3 && c == 0xED && data[i + 1] >= 0xA0) valid = false;
      if (width == 4 && c == 0xF0 && data[i + 1] < 0x90) valid = false;
      if (width == 4 && c == 0xF4 && data[i + 1] >= 0x90) valid = false;
    }
    if (!valid) {
      ++i;
      continue;
    }
    clean.append(text + i, width);
    i += width;
  }
  return clean;
}

}  // namespace

extern "C" {

// 成功は1、失敗は0。
int UtauTTSOpenJTalkInit(const char* dictionary_path) {
  if (dictionary_path == nullptr || dictionary_path[0] == '\0') {
    set_error("dictionary path is empty");
    return 0;
  }
  if (!g_initialized) {
    Mecab_initialize(&g_mecab);
    NJD_initialize(&g_njd);
    g_initialized = true;
  }
  if (!Mecab_load(&g_mecab, dictionary_path)) {
    g_loaded = false;
    set_error("failed to load Open JTalk dictionary");
    return 0;
  }
  g_loaded = true;
  return 1;
}

// 戻り値はTSVのバイト数（NULを除く）。失敗は0、出力先が足りないときは必要なバイト数（NULを含む）の負数。
// 列: string, pos, pos_group1, ctype, cform, orig, read, pron, acc, mora_size, chain_rule, chain_flag
int UtauTTSOpenJTalkRun(const char* text, char* output, int output_capacity) {
  if (!g_loaded) {
    set_error("dictionary is not loaded");
    return 0;
  }
  if (text == nullptr || output == nullptr || output_capacity <= 0) {
    set_error("invalid Open JTalk buffers");
    return 0;
  }
  const std::string sanitized = sanitize_utf8(text);
  std::vector<char> buffer(sanitized.size() * 3 + 1);
  text2mecab(buffer.data(), sanitized.c_str());
  if (!Mecab_analysis(&g_mecab, buffer.data())) {
    set_error("MeCab analysis failed");
    return 0;
  }
  mecab2njd(&g_njd, Mecab_get_feature(&g_mecab), Mecab_get_size(&g_mecab));
  njd_set_pronunciation(&g_njd);
  njd_set_digit(&g_njd);
  njd_set_accent_phrase(&g_njd);
  njd_set_accent_type(&g_njd);
  njd_set_unvoiced_vowel(&g_njd);
  njd_set_long_vowel(&g_njd);

  std::string out;
  for (NJDNode* node = g_njd.head; node != nullptr; node = node->next) {
    append_escaped_field(out, NJDNode_get_string(node));
    append_escaped_field(out, NJDNode_get_pos(node));
    append_escaped_field(out, NJDNode_get_pos_group1(node));
    append_escaped_field(out, NJDNode_get_ctype(node));
    append_escaped_field(out, NJDNode_get_cform(node));
    append_escaped_field(out, NJDNode_get_orig(node));
    append_escaped_field(out, NJDNode_get_read(node));
    append_escaped_field(out, NJDNode_get_pron(node));
    out += std::to_string(NJDNode_get_acc(node));
    out += '\t';
    out += std::to_string(NJDNode_get_mora_size(node));
    out += '\t';
    append_escaped_field(out, NJDNode_get_chain_rule(node));
    out += std::to_string(NJDNode_get_chain_flag(node));
    out += '\n';
  }

  NJD_refresh(&g_njd);
  Mecab_refresh(&g_mecab);

  if (static_cast<int>(out.size()) + 1 > output_capacity) {
    set_error("output buffer is too small");
    return -(static_cast<int>(out.size()) + 1);
  }
  std::memcpy(output, out.data(), out.size());
  output[out.size()] = '\0';
  return static_cast<int>(out.size());
}

const char* UtauTTSOpenJTalkError(void) { return g_error; }

// ライブラリを解放する前に、辞書と解析の資源を返す。
void UtauTTSOpenJTalkClose(void) {
  if (g_initialized) {
    Mecab_clear(&g_mecab);
    NJD_clear(&g_njd);
  }
  g_initialized = false;
  g_loaded = false;
}

}  // extern "C"
