import sys, json

def report(name, level, url):
    print('[FIND] ' + json.dumps({'name': name, 'detail': '命中特征', 'level': level, 'url': url}))

def main():
    try:
        flow = json.load(sys.stdin)
    except Exception:
        return
    target = flow.get('url', '')
    if not target:
        return
    # 本地分析：检查请求 URL/方法/参数中的漏洞特征（被动流量无 HTTP）
    body = (target + ' ' + flow.get('method', '') + ' ' + flow.get('body', '')).lower()
        signs = ["169.254.169.254", "cloud", "instance-id", "metadata"]
    for s in signs:
        if s in body:
            report('SSRF检测', 'medium', target)
            break

main()
