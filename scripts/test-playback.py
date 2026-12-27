"""Run the built React UI in headless Edge with a synthetic, local Wails bridge."""

from pathlib import Path
from playwright.sync_api import expect, sync_playwright

DIST = Path(__file__).resolve().parents[1] / "frontend/dist"
ORIGIN = "https://vault.test/"
BRIDGE = """
window.urls = new Set();
const create = URL.createObjectURL, revoke = URL.revokeObjectURL;
URL.createObjectURL = blob => {
  const url = create(blob);
  urls.add(url);
  return url;
};
URL.revokeObjectURL = url => { urls.delete(url); revoke(url); };
window.runtime = {
  EventsOn: (name, fn) => {window.locked = fn; return () => {}},
  WindowFullscreen: () => window.full = true,
  WindowUnfullscreen: () => window.full = false,
  WindowIsFullscreen: async () => window.full
};
const photos = Array.from({length:4}, (_,i) => ({
  ID: String(i), Name: "private"+i+".png", Day: "2024-05-0"+(4-i)
}));
function image(id) {
  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d");
  ctx.fillStyle = ["red","blue","green","yellow"][id];
  ctx.fillRect(0,0,300,150);
  return {Mime:"image/png",Data:canvas.toDataURL().split(",")[1]};
}
let list = [], pos = 0, seconds;
window.shown = [];
function frame() {
  const id = list[pos].ID;
  shown.push(id);
  const photo = image(id);
  if (pos && window.bad) photo.Data = "AAAA";
  return {Number:pos+1,Total:list.length,Seconds:seconds,Image:photo};
}
window.go = {main:{App:{
  Activity: async () => {},
  Lock: async () => window.locked(),
  Choose: async () => "Private vault",
  Open: async () => ({Session:"test",Photos:"4"}),
  ListPhotos: async () => ({Items:photos,Total:4,Next:"",Preparing:false}),
  ReadPhoto: async (s,id) => image(id),
  Review: async (s,action,id) => {
    const i = list.findIndex(p => p.ID===id);
    if (action==="add") list.push(photos[+id]);
    if (action==="remove") list.splice(i,1);
    if (action==="earlier"||action==="later")
      list.splice(i+(action==="earlier"?-1:1),0,list.splice(i,1)[0]);
    if (action==="sort"||action==="add") list.sort((a,b)=>a.Day.localeCompare(b.Day));
    return [...list];
  },
  PrepareShow: async () => ({Ticket:"confirmed",Label:"Test screen"}),
  StartShow: async (s,t,n) => {
    if (!window.full || t!=="confirmed" || document.querySelector(".gallery") || urls.size)
      throw Error("Private workspace still visible");
    seconds=n;
    return frame();
  },
  PauseShow: async () => {},
  Step: async (s,d) => {pos+=d; return frame()}
}}};
"""


def serve(route):
    url = route.request.url
    if url.startswith(ORIGIN):
        asset = (DIST / (url[len(ORIGIN):].split("?")[0] or "index.html")).resolve()
        if asset.is_relative_to(DIST) and asset.is_file():
            return route.fulfill(path=asset)
    route.abort()


def exercise(browser, scenario):
    page = browser.new_page(viewport={"width": 840, "height": 670})
    page.set_default_timeout(7000)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.route("**/*", serve)
    page.add_init_script(BRIDGE)
    page.goto(ORIGIN)

    def button(label):
        return page.get_by_role("button", name=label, exact=True)

    button("Choose folder").click()
    page.locator("#pass").fill("dummy fixture passphrase")
    button("Unlock vault").click()
    page.locator(".family-link").click()
    expect(button("Set up playback")).to_have_count(0)
    button("Browse photos").click()
    page.locator(".tile").first.click()
    for i in range(4):
        if i:
            page.keyboard.press("ArrowRight")
        if i != 1:
            button("Add to slideshow").click()
            expect(button("In slideshow")).to_be_visible()
    page.keyboard.press("Escape")
    expect(page.locator(".selected-slide")).to_have_count(3)
    page.locator(".family-link").click()
    order = page.locator(".review-label b")
    expect(order).to_have_text(["private3.png", "private2.png", "private0.png"])
    button("Later").click()
    expect(order.first).to_have_text("private2.png")
    button("Earlier").click()
    button("Capture order").click()
    button("Next selection").click()
    button("Remove").click()
    expect(order).to_have_text(["private3.png", "private0.png"])
    expect(page.locator("select")).to_have_value("5")
    page.locator("select").select_option("2")
    button("Set up playback").click()
    expect(page.locator(".gallery")).to_have_count(0)
    button("Play on this screen").click()
    expect(page.locator(".player img")).to_be_visible()
    page.keyboard.press("Space")
    expect(button("Resume slideshow")).to_be_enabled()
    expect(page.locator(".player")).not_to_contain_text("private")
    status = page.locator(".player [role=status]")
    if scenario == "complete":
        page.wait_for_timeout(2200)  # Pause must outlast one slide interval.
    expect(status).to_have_text("1 / 2")
    if scenario == "decode":
        page.evaluate("window.bad = true")
    page.keyboard.press("ArrowRight")
    expected = ["3", "0"]
    if scenario != "decode":
        expect(status).to_have_text("2 / 2")
        button("Previous slide").click()
        expect(status).to_have_text("1 / 2")
        expected.append("3")
        if scenario == "escape":
            page.keyboard.press("Escape")
        else:
            button("Resume slideshow").click()
            expect(status).to_have_text("2 / 2")
            expected.append("0")
    expect(button("Unlock vault")).to_be_disabled()
    assert page.evaluate("window.shown") == expected
    page.wait_for_function("window.urls.size===0 && !window.full")
    assert not errors, errors
    page.close()
    print(f"Playback passed ({scenario})")


if __name__ == "__main__":
    with sync_playwright() as pw:
        browser = pw.chromium.launch(channel="msedge", headless=True)
        for case in ("complete", "escape", "decode"):
            exercise(browser, case)
        browser.close()
