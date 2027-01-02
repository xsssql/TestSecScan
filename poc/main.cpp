// WASM POC: SQL注入检测
__attribute__((import_module("env"), import_name("scan_http")))
extern "C" int scan_http(int method_ptr, int method_len, int url_ptr, int url_len,
                         int body_ptr, int body_len, int out_ptr, int out_cap);

#include <string>
#include <cstring>
#include <cstdio>
#include <cstdlib>
#include <algorithm>


static void report(const std::string &name, const std::string &url) {
    printf("[FIND] {\"name\":\"%s\",\"detail\":\"detected\",\"level\":\"high\",\"url\":\"%s\"}\n", name.c_str(), url.c_str());
}

int main() {
    const char *target = getenv("SCAN_URL");
    if (!target || !*target) return 0;
    const char *method = getenv("SCAN_METHOD");
    if (!method || !*method) method = "GET";
    const char *reqbody = getenv("SCAN_BODY");
    if (!reqbody) reqbody = "";

    std::string payload = "' OR 1=1-- -";
    std::string url = std::string(target) + (strchr(target, '?') ? "&" : "?") + "q=" + payload;

    char out[65536];
    int n = scan_http((int)(long)method, (int)strlen(method), (int)(long)url.c_str(), (int)url.size(),
                      (int)(long)reqbody, (int)strlen(reqbody), (int)(long)out, (int)sizeof(out));
    if (n <= 0) return 0;
    std::string body(out, n);
        std::string low = body;
    std::transform(low.begin(), low.end(), low.begin(), ::tolower);
    const char *signs[] = {"syntax error", "sqlstate", "you have an error in your sql", "mysql_fetch", "ora-", "postgres", "sqlite3", "odbc", 0};
    for (int i = 0; signs[i]; i++) {
        if (low.find(signs[i]) != std::string::npos) { report("SQL注入检测", url); break; }
    }
    return 0;
}
