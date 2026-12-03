#!/usr/bin/env node
/* Render the FileForge brand manual from manual.html to brand-manual.pdf. */
const fs = require("fs");
const path = require("path");
const { pathToFileURL } = require("url");
const { execFileSync } = require("child_process");

const puppeteerPath = path.join(__dirname, "../../frontend/node_modules/puppeteer");
let puppeteer;
try {
  puppeteer = require(puppeteerPath);
} catch (error) {
  console.error(`Missing Puppeteer at ${puppeteerPath}. Run npm install in frontend/.`);
  process.exit(1);
}

function resolveChrome() {
  const candidates = [
    process.env.CHROME_BIN,
    "brave",
    "brave-browser",
    "chromium",
    "chromium-browser",
    "google-chrome",
    "google-chrome-stable",
  ].filter(Boolean);
  for (const candidate of candidates) {
    if (candidate.includes("/")) {
      if (fs.existsSync(candidate)) return candidate;
      continue;
    }
    try {
      return execFileSync("which", [candidate], { encoding: "utf8" }).trim();
    } catch {
      // Try the next browser.
    }
  }
  return null;
}

(async () => {
  const executablePath = resolveChrome();
  if (!executablePath) {
    console.error("No Chromium-based browser found. Set CHROME_BIN or install Brave/Chromium.");
    process.exit(1);
  }

  const browser = await puppeteer.launch({
    executablePath,
    headless: "new",
    args: ["--no-sandbox", "--allow-file-access-from-files", "--disable-gpu"],
  });
  const books = [
    { html: "manual.html", pdf: "brand-manual.pdf" },
    { html: "manual-es.html", pdf: "brand-manual-es.pdf" },
  ];

  for (const book of books) {
    const page = await browser.newPage();
    await page.goto(pathToFileURL(path.join(__dirname, book.html)).href, {
      waitUntil: "networkidle0",
    });
    await page.evaluate(() => document.fonts.ready);
    const broken = await page.evaluate(() =>
      Array.from(document.images)
        .filter((image) => !image.complete || image.naturalWidth === 0)
        .map((image) => image.currentSrc),
    );
    if (broken.length > 0) {
      await browser.close();
      console.error(`Broken images in ${book.html}:\n` + broken.join("\n"));
      process.exit(1);
    }

    await page.pdf({
      path: path.join(__dirname, book.pdf),
      width: "297mm",
      height: "210mm",
      printBackground: true,
      margin: { top: 0, right: 0, bottom: 0, left: 0 },
      preferCSSPageSize: true,
    });
    await page.close();
    console.log(`Wrote docs/brand/${book.pdf}`);
  }
  await browser.close();
})();
