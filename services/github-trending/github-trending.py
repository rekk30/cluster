import json
import time
from concurrent.futures import ThreadPoolExecutor
from html.parser import HTMLParser
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.request import Request, urlopen


class TrendingParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.items = []
        self.item = None
        self.depth = 0
        self.heading_depth = None
        self.capture = None

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if self.item is None:
            if tag == "article" and "Box-row" in attrs.get("class", ""):
                self.item = {"name": "", "description": "", "language": "", "stars": "", "forks": "", "stars_today": ""}
                self.depth = 1
            return

        self.depth += 1
        classes = attrs.get("class", "")
        href = attrs.get("href", "")
        if tag == "h2":
            self.heading_depth = self.depth
        elif tag == "a" and self.heading_depth is not None and href.count("/") == 2 and not self.item.get("url"):
            self.item["url"] = f"https://github.com{href}"
            self.capture = ("name", tag)
        elif tag == "p" and "col-9" in classes:
            self.capture = ("description", tag)
        elif tag == "span" and attrs.get("itemprop") == "programmingLanguage":
            self.capture = ("language", tag)
        elif tag == "a" and href.endswith("/stargazers"):
            self.capture = ("stars", tag)
        elif tag == "a" and href.endswith("/forks"):
            self.capture = ("forks", tag)
        elif tag == "span" and "float-sm-right" in classes:
            self.capture = ("stars_today", tag)

    def handle_data(self, data):
        if self.item is not None and self.capture:
            key, _ = self.capture
            self.item[key] += data

    def handle_endtag(self, tag):
        if self.item is None:
            return
        if self.capture and self.capture[1] == tag:
            key, _ = self.capture
            self.item[key] = " ".join(self.item[key].split())
            self.capture = None
        if tag == "h2":
            self.heading_depth = None
        self.depth -= 1
        if self.depth == 0:
            if self.item.get("url"):
                self.items.append(self.item)
            self.item = None


cache = {"at": 0, "items": []}
languages = ["python", "javascript", "typescript", "go", "rust", "java", "c", "cpp", "c-sharp", "ruby", "php", "swift", "kotlin", "dart", "shell", "html", "css", "jupyter-notebook", "lua", "zig"]


def fetch(url):
    request = Request(url, headers={"User-Agent": "github-trending-dashboard"})
    with urlopen(request, timeout=20) as response:
        parser = TrendingParser()
        parser.feed(response.read().decode())
    return parser.items


def trending():
    if time.time() - cache["at"] < 1800:
        return cache["items"]
    items = fetch("https://github.com/trending?since=daily")
    with ThreadPoolExecutor(max_workers=8) as executor:
        for language_items in executor.map(fetch, [f"https://github.com/trending/{language}?since=daily" for language in languages]):
            items.extend(language_items)
    seen = set()
    items = [item for item in items if item["url"] not in seen and not seen.add(item["url"])][:100]
    cache["at"] = time.time()
    cache["items"] = items
    return cache["items"]


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/trending":
            self.send_error(404)
            return
        try:
            body = json.dumps({"items": trending()}).encode()
        except Exception as error:
            self.send_error(502, str(error))
            return
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_):
        pass


HTTPServer(("0.0.0.0", 8091), Handler).serve_forever()
