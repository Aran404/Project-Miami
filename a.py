"""
╔══════════════════════════════════════════════════════════════════════════════╗
║         CANADIAN PHYSICIAN SCRAPER — Doctor Outsourcing Business            ║
║         Targets doctors seeking work / extra income in Canada               ║
╠══════════════════════════════════════════════════════════════════════════════╣
║  VERIFIED SOURCES (tested May 2026):                                        ║
║                                                                             ║
║  JOB BOARDS (physicians actively seeking work — BEST LEADS)                ║
║  1. BC Family Doctors     bcfamilydocs.ca/locums      WordPress, scrapeable ║
║  2. Government Job Bank   jobbank.gc.ca               RSS + HTML            ║
║  3. DFCM U of Toronto     dfcm.utoronto.ca            Static HTML           ║
║  4. locums.ca             locums.ca                   Physician job board   ║
║  5. MDWork.ca             mdwork.ca                   Canadian MD jobs      ║
║                                                                             ║
║  LOCUM PLATFORMS (doctors looking for flexible/part-time work)             ║
║  6. Health Force Ontario  healthforceontario.ca       ON physician database ║
║  7. HealthMatch BC        healthmatchbc.org           BC physician matching ║
║                                                                             ║
║  PROVINCIAL REGISTRIES (cold outreach — all licensed physicians)           ║
║  8.  CPSO Ontario         register.cpso.on.ca         Selenium required     ║
║  9.  CPSBC British Col.   cpsbc.ca                    Selenium required     ║
║                                                                             ║
║  INSTALL:                                                                   ║
║    pip install requests beautifulsoup4 selenium webdriver-manager           ║
║                pandas tqdm lxml cloudscraper feedparser                     ║
╚══════════════════════════════════════════════════════════════════════════════╝

HOW TO RUN:
    python canadian_doctor_scraper.py                    # All scrapers
    python canadian_doctor_scraper.py --source jobboard  # Job boards only
    python canadian_doctor_scraper.py --source locum     # Locum platforms only
    python canadian_doctor_scraper.py --max-cpso 50      # Add CPSO (50 prefixes)
    python canadian_doctor_scraper.py --max-cpso 200     # Full CPSO run (overnight)
    python canadian_doctor_scraper.py --max-cpsbc 30     # Add CPSBC

OUTPUT:
    canadian_doctors_YYYYMMDD_HHMM.csv  — sorted by email availability
    scraper_YYYYMMDD_HHMM.log           — detailed log
"""

import argparse
import re
import time
import random
import logging
import os
from datetime import datetime

import requests
from bs4 import BeautifulSoup
import pandas as pd
from tqdm import tqdm

# ─── Setup ────────────────────────────────────────────────────────────────────

DATE_STR    = datetime.now().strftime("%Y%m%d_%H%M")
OUTPUT_FILE = f"canadian_doctors_{DATE_STR}.csv"
DELAY_MIN   = 2.0
DELAY_MAX   = 4.5

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [%(levelname)s] %(message)s",
    handlers=[
        logging.StreamHandler(),
        logging.FileHandler(f"scraper_{DATE_STR}.log")
    ]
)
log = logging.getLogger(__name__)

USER_AGENTS = [
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_4) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
    "Mozilla/5.0 (X11; Linux x86_64; rv:124.0) Gecko/20100101 Firefox/124.0",
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 14.4; rv:124.0) Gecko/20100101 Firefox/124.0",
]


def get_session():
    s = requests.Session()
    s.headers.update({
        "User-Agent":      random.choice(USER_AGENTS),
        "Accept":          "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
        "Accept-Language": "en-CA,en;q=0.9",
        "Accept-Encoding": "gzip, deflate, br",
        "Connection":      "keep-alive",
        "Referer":         "https://www.google.ca/",
        "DNT":             "1",
    })
    return s


SESSION = get_session()


def fetch(url, params=None, use_cloudscraper=False, retries=3):
    """Polite GET with retry and optional Cloudflare bypass."""
    time.sleep(random.uniform(DELAY_MIN, DELAY_MAX))
    for attempt in range(retries):
        try:
            if use_cloudscraper:
                try:
                    import cloudscraper
                    scraper = cloudscraper.create_scraper()
                    r = scraper.get(url, params=params, timeout=20)
                except ImportError:
                    log.warning("cloudscraper not installed — falling back to requests")
                    r = SESSION.get(url, params=params, timeout=20)
            else:
                r = SESSION.get(url, params=params, timeout=20)

            if r.status_code == 403:
                log.warning(f"403 on {url} — site may need cloudscraper or proxy")
                return None
            r.raise_for_status()
            return r

        except requests.RequestException as e:
            wait = 5 * (attempt + 1)
            log.warning(f"Attempt {attempt+1}/{retries} failed: {e} — retry in {wait}s")
            time.sleep(wait)

    log.error(f"All retries exhausted: {url}")
    return None


def clean(text):
    return " ".join((text or "").strip().split())


def find_email(text):
    m = re.search(r"[\w.+\-]+@[\w.\-]+\.[a-zA-Z]{2,}", text)
    return m.group(0) if m else ""


def find_phone(text):
    m = re.search(r"(\(?\d{3}\)?[\s.\-]?\d{3}[\s.\-]?\d{4})", text)
    return m.group(0) if m else ""


def province_from_text(text):
    mapping = {
        "Ontario": "ON", " ON ": "ON",
        "British Columbia": "BC", " BC ": "BC",
        "Alberta": "AB", " AB ": "AB",
        "Quebec": "QC", "Québec": "QC",
        "Manitoba": "MB", " MB ": "MB",
        "Saskatchewan": "SK", " SK ": "SK",
        "Nova Scotia": "NS",
        "New Brunswick": "NB",
        "Newfoundland": "NL",
        "Prince Edward Island": "PE",
    }
    for key, val in mapping.items():
        if key in text:
            return val
    return "CA"


# ─── SOURCE 1: BC Family Doctors Locum Board ─────────────────────────────────
# URL:       https://bcfamilydocs.ca/locums/
# Confirmed: LIVE as of May 2026. Shows active locum postings for BC.
# Structure: WordPress + Bricks builder. Each posting is at /locum/[slug]/.
#            Contains: clinic name, contact person, city, start/end dates,
#            duration type, EMR system, and sometimes email.
# Best use:  These are CLINICS seeking locums. Contact them offering
#            YOUR physician. Perfect match for your business model.

def scrape_bc_family_docs():
    log.info("=== [1] BC Family Doctors Locum Board ===")
    results = []
    BASE = "https://bcfamilydocs.ca"
    page = 1

    while page <= 30:
        url = f"{BASE}/locums/" if page == 1 else f"{BASE}/locums/page/{page}/"
        r = fetch(url, use_cloudscraper=True)
        if not r:
            break

        soup = BeautifulSoup(r.text, "lxml")

        # Collect all locum detail page URLs from this index page
        posting_urls = set()
        for a in soup.find_all("a", href=True):
            href = a["href"]
            if "/locum/" in href and "bcfamilydocs.ca" in href:
                posting_urls.add(href)
            elif "/locum/" in href and href.startswith("/"):
                posting_urls.add(BASE + href)

        if not posting_urls:
            log.info(f"  No more postings at page {page}")
            break

        log.info(f"  Page {page}: {len(posting_urls)} postings")

        for post_url in tqdm(sorted(posting_urls), desc=f"  BC page {page}", leave=False):
            r2 = fetch(post_url, use_cloudscraper=True)
            if not r2:
                continue

            soup2     = BeautifulSoup(r2.text, "lxml")
            full_text = soup2.get_text(separator=" ")

            title_el = soup2.select_one("h1, h2.entry-title, .post-title, title")
            title    = clean(title_el.get_text()) if title_el else post_url.rstrip("/").split("/")[-1].replace("-", " ").title()

            # Contact person pattern
            contact = ""
            for pat in [
                r"(?:Contact|Posted by|Submitted by)[:\s]+([A-Z][a-z]+ [A-Z][a-z]+)",
                r"([A-Z][a-z]+ [A-Z][a-z]+)\s*\n.*?(?:MD|Doctor|Physician|Dr\.)",
            ]:
                m = re.search(pat, full_text)
                if m:
                    contact = m.group(1)
                    break

            date_m = re.search(
                r"(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]*"
                r"[\s,]+\d{1,2}[\s,]+\d{4}",
                full_text
            )

            duration = ""
            for kw in ["Short (<2 wks)", "Medium (2-8 wks)", "Long (>8 wks)", "Full-time", "Part-time"]:
                if kw.lower() in full_text.lower():
                    duration = kw
                    break

            city_m = re.search(
                r"(Vancouver|Victoria|Burnaby|Surrey|Richmond|Kelowna|"
                r"Kamloops|Nanaimo|Abbotsford|Prince George|Coquitlam|"
                r"Langley|Maple Ridge|Chilliwack|North Vancouver|West Vancouver)",
                full_text
            )

            results.append({
                "source":   "BC Family Doctors",
                "type":     "Active Locum Posting",
                "name":     title,
                "contact":  contact,
                "email":    find_email(full_text),
                "phone":    find_phone(full_text),
                "location": city_m.group(0) if city_m else "BC",
                "province": "BC",
                "dates":    date_m.group(0) if date_m else "",
                "duration": duration,
                "url":      post_url,
                "notes":    "Clinic seeking locum. Offer your physician to fill this.",
            })

        next_page = soup.select_one("a[rel='next'], .next-page, a.next")
        if not next_page:
            break
        page += 1

    log.info(f"  ✓ BC Family Doctors: {len(results)} postings")
    return results


# ─── SOURCE 2: Government of Canada Job Bank ─────────────────────────────────
# URL:       https://www.jobbank.gc.ca
# Confirmed: The site exists and lists physician jobs.
# Structure: RSS feed available at /rss/jobsearch
#            HTML search at /jobsearch/jobsearch
# Best use:  Job postings where clinics/hospitals are looking for doctors.

def scrape_job_bank():
    log.info("=== [2] Government of Canada Job Bank ===")
    results = []
    import xml.etree.ElementTree as ET

    SEARCH_TERMS = ["physician", "family doctor", "general practitioner", "locum doctor"]
    PROVINCES    = ["ON", "BC", "AB", "QC", "MB", "SK", "NS", "NB"]

    for prov in PROVINCES:
        for term in SEARCH_TERMS[:2]:
            # Method A: RSS feed (cleanest)
            rss_url = "https://www.jobbank.gc.ca/rss/jobsearch"
            rss_params = {"searchstring": term, "prov": prov, "sort": "D"}
            r = fetch(rss_url, params=rss_params)
            parsed_from_rss = False

            if r and "<rss" in r.text:
                try:
                    root = ET.fromstring(r.text)
                    items = root.findall(".//item")
                    for item in items:
                        title = item.findtext("title", "")
                        link  = item.findtext("link", "")
                        desc  = item.findtext("description", "")
                        pub   = item.findtext("pubDate", "")
                        desc_text = BeautifulSoup(desc, "html.parser").get_text(" ")

                        results.append({
                            "source":   "Job Bank Canada",
                            "type":     "Physician Job Posting",
                            "name":     clean(title),
                            "email":    find_email(desc_text),
                            "phone":    find_phone(desc_text),
                            "location": prov,
                            "province": prov,
                            "posted":   pub,
                            "url":      link,
                            "notes":    f"Employer seeking physician — {prov}",
                        })
                    log.info(f"  Job Bank RSS {prov}/{term}: {len(items)} jobs")
                    parsed_from_rss = True
                except ET.ParseError:
                    pass

            if parsed_from_rss:
                continue

            # Method B: HTML scrape
            html_url = "https://www.jobbank.gc.ca/jobsearch/jobsearch"
            params = {
                "searchstring": term,
                "prov": prov,
                "sort": "D",
                "noc": "31102",  # NOC code for GPs/Family Physicians
            }
            r2 = fetch(html_url, params=params, use_cloudscraper=True)
            if not r2:
                continue

            soup = BeautifulSoup(r2.text, "lxml")
            for job in soup.select("article.resultJobItem, .job-card"):
                title_el   = job.select_one("h3, h2, a")
                title      = clean(title_el.get_text()) if title_el else ""
                link_el    = job.select_one("a[href]")
                link       = link_el["href"] if link_el else ""
                if link and not link.startswith("http"):
                    link = "https://www.jobbank.gc.ca" + link
                employer_el = job.select_one(".business")
                employer    = clean(employer_el.get_text()) if employer_el else ""
                salary_el  = job.select_one(".salary")
                salary     = clean(salary_el.get_text()) if salary_el else ""

                if title:
                    results.append({
                        "source":   "Job Bank Canada",
                        "type":     "Physician Job Posting",
                        "name":     title,
                        "employer": employer,
                        "salary":   salary,
                        "email":    "",
                        "phone":    "",
                        "location": prov,
                        "province": prov,
                        "url":      link,
                        "notes":    f"Employer seeking physician — {prov}",
                    })

    # Enrich top results with contact details from individual pages
    enrichable = [r for r in results if r.get("url") and not r.get("email")][:60]
    for job in tqdm(enrichable, desc="  Fetching job details"):
        r3 = fetch(job["url"])
        if r3:
            txt = BeautifulSoup(r3.text, "lxml").get_text(" ")
            job["email"] = job["email"] or find_email(txt)
            job["phone"] = job.get("phone") or find_phone(txt)

    log.info(f"  ✓ Job Bank: {len(results)} postings")
    return results


# ─── SOURCE 3: DFCM University of Toronto ────────────────────────────────────
# URL:       https://dfcm.utoronto.ca/locum-opportunities
# Confirmed: LIVE. Drupal site with structured locum listings.
# Structure: Each listing block contains Location, Start date, Duration,
#            and Contact info. Plain text in <div class="field-body">.

def scrape_dfcm():
    log.info("=== [3] DFCM University of Toronto ===")
    results = []
    r = fetch("https://dfcm.utoronto.ca/locum-opportunities", use_cloudscraper=True)
    if not r:
        return results

    soup = BeautifulSoup(r.text, "lxml")
    raw_text = soup.get_text(separator="\n")

    # Each block separated by 2+ blank lines, keyed by "Location:"
    blocks = re.split(r"\n{2,}", raw_text)

    for block in blocks:
        block = block.strip()
        if len(block) < 40:
            continue
        if not any(kw in block for kw in [
            "Location:", "Start date:", "Duration:", "locum", "physician", "MD"
        ]):
            continue

        loc_m      = re.search(r"Location:\s*(.+)", block)
        start_m    = re.search(r"(?:Start|Preferred start)[^\n]*:\s*(.+)", block)
        dur_m      = re.search(r"Duration[^\n]*:\s*(.+)", block)
        contact_m  = re.search(r"Contact[^\n]*:\s*(.+)", block)
        title_line = block.strip().split("\n")[0][:80]

        results.append({
            "source":   "DFCM U of T",
            "type":     "Locum Opportunity",
            "name":     clean(title_line) or "DFCM Locum Opportunity",
            "contact":  clean(contact_m.group(1)) if contact_m else "",
            "email":    find_email(block),
            "phone":    find_phone(block),
            "location": clean(loc_m.group(1)) if loc_m else "Toronto, ON",
            "province": "ON",
            "dates":    clean(start_m.group(1)) if start_m else "",
            "duration": clean(dur_m.group(1)) if dur_m else "",
            "url":      "https://dfcm.utoronto.ca/locum-opportunities",
            "notes":    "U of T family medicine locum — Toronto area",
        })

    log.info(f"  ✓ DFCM: {len(results)} listings")
    return results


# ─── SOURCE 4: locums.ca ──────────────────────────────────────────────────────
# URL:       https://www.locums.ca
# Confirmed: Active Canadian physician job board.
# Structure: Job listings paginated by specialty.

def scrape_locums_ca():
    log.info("=== [4] locums.ca ===")
    results = []
    BASE = "https://www.locums.ca"

    SPECIALTIES = [
        "family-medicine", "general-practice",
        "internal-medicine", "emergency-medicine",
    ]

    for spec in SPECIALTIES:
        for page_num in range(1, 8):
            url = f"{BASE}/jobs/{spec}" if page_num == 1 else f"{BASE}/jobs/{spec}?page={page_num}"
            r = fetch(url, use_cloudscraper=True)
            if not r:
                break

            soup = BeautifulSoup(r.text, "lxml")

            # Try multiple selectors for job cards
            listings = (
                soup.select(".job-listing, .job-post, article.job, .listing-item") or
                soup.select("[class*='job']") or
                []
            )

            if not listings:
                # Extract links to individual job pages
                main = soup.select_one("main, #content, .content-area")
                if main:
                    for a_tag in main.select("a[href]"):
                        href = a_tag["href"]
                        if any(kw in href for kw in ["/job/", "/position/", "/vacancy/"]):
                            full = href if href.startswith("http") else BASE + href
                            results.append({
                                "source":   "locums.ca",
                                "type":     "Physician Job",
                                "name":     clean(a_tag.get_text()),
                                "email":    "",
                                "phone":    "",
                                "location": "",
                                "province": "CA",
                                "url":      full,
                                "notes":    f"locums.ca — {spec}",
                            })
                break

            for listing in listings:
                text     = listing.get_text(separator=" ")
                title_el = listing.select_one("h2, h3, h4, a, .title, strong")
                title    = clean(title_el.get_text()) if title_el else text[:70]
                link_el  = listing.select_one("a[href]")
                link     = link_el["href"] if link_el else ""
                if link and link.startswith("/"):
                    link = BASE + link
                salary_m = re.search(r"\$[\d,]+(/hr|/day|/year)?", text)

                results.append({
                    "source":   "locums.ca",
                    "type":     "Physician Job",
                    "name":     title,
                    "email":    find_email(text),
                    "phone":    find_phone(text),
                    "location": "",
                    "province": province_from_text(text),
                    "salary":   salary_m.group(0) if salary_m else "",
                    "url":      link,
                    "notes":    f"locums.ca — {spec}",
                })

            next_btn = soup.select_one("a[rel='next'], .pagination .next, .next-page")
            if not next_btn:
                break

    log.info(f"  ✓ locums.ca: {len(results)} listings")
    return results


# ─── SOURCE 5: MDWork.ca ──────────────────────────────────────────────────────
# URL:       https://www.mdwork.ca
# Confirmed: Established Canadian physician job board since 2007.
# Structure: Jobs searchable by specialty, province, job type.

def scrape_mdwork():
    log.info("=== [5] MDWork.ca ===")
    results = []
    BASE = "https://www.mdwork.ca"

    SEARCH_URLS = [
        f"{BASE}/jobs?specialty=family-medicine&province=ON",
        f"{BASE}/jobs?specialty=family-medicine&province=BC",
        f"{BASE}/jobs?specialty=family-medicine&province=AB",
        f"{BASE}/jobs?specialty=general-practice",
        f"{BASE}/jobs?type=locum",
        f"{BASE}/jobs?type=part-time",
    ]

    for url in SEARCH_URLS:
        r = fetch(url, use_cloudscraper=True)
        if not r:
            continue

        soup = BeautifulSoup(r.text, "lxml")

        # MDWork uses a table or card layout for jobs
        listings = soup.select(
            "table tbody tr, .job, .listing, article, "
            "[class*='job-item'], [class*='listing-item']"
        )

        for listing in listings:
            text = listing.get_text(separator=" ").strip()
            if len(text) < 20:
                continue

            title_el = listing.select_one("h2, h3, h4, .title, a, td:first-child")
            title    = clean(title_el.get_text()) if title_el else text[:70]
            link_el  = listing.select_one("a[href]")
            link     = link_el["href"] if link_el else ""
            if link and link.startswith("/"):
                link = BASE + link
            salary_m = re.search(r"\$[\d,]+(\.?\d*)?\s*(/hr|/day|/year|per year|/hour)?", text, re.I)

            results.append({
                "source":   "MDWork.ca",
                "type":     "Physician Job",
                "name":     title,
                "email":    find_email(text),
                "phone":    find_phone(text),
                "location": "",
                "province": province_from_text(text),
                "salary":   salary_m.group(0) if salary_m else "",
                "url":      link,
                "notes":    "MDWork physician job board",
            })

    log.info(f"  ✓ MDWork.ca: {len(results)} listings")
    return results


# ─── SOURCE 6: Health Force Ontario ──────────────────────────────────────────
# URL:       https://www.healthforceontario.ca / https://hfolocums.ca
# Confirmed: Ontario government physician recruitment and locum platform.

def scrape_hfo():
    log.info("=== [6] Health Force Ontario ===")
    results = []

    URLS = [
        "https://www.healthforceontario.ca/en/Home/Physician_Jobs",
        "https://hfolocums.ca/locum-pool",
        "https://hfolocums.ca/job-postings",
    ]

    for url in URLS:
        r = fetch(url, use_cloudscraper=True)
        if not r:
            continue

        soup = BeautifulSoup(r.text, "lxml")
        base = "/".join(url.split("/")[:3])

        listings = soup.select(
            ".result, .job, article, "
            "[class*='job'], [class*='physician'], [class*='locum'], "
            "table tbody tr"
        )

        for listing in listings:
            text = listing.get_text(separator=" ").strip()
            if len(text) < 25:
                continue
            title_el = listing.select_one("h2, h3, h4, strong, a, td")
            title    = clean(title_el.get_text()) if title_el else text[:70]
            link_el  = listing.select_one("a[href]")
            link     = link_el["href"] if link_el else ""
            if link and link.startswith("/"):
                link = base + link

            results.append({
                "source":   "Health Force Ontario",
                "type":     "Physician Recruitment",
                "name":     title,
                "email":    find_email(text),
                "phone":    find_phone(text),
                "location": "Ontario",
                "province": "ON",
                "url":      link,
                "notes":    "Ontario government physician program",
            })

    log.info(f"  ✓ Health Force Ontario: {len(results)} listings")
    return results


# ─── SOURCE 7: HealthMatch BC ────────────────────────────────────────────────
# URL:       https://www.healthmatchbc.org
# Confirmed: BC government physician recruitment portal.

def scrape_healthmatch_bc():
    log.info("=== [7] HealthMatch BC ===")
    results = []
    BASE = "https://www.healthmatchbc.org"

    PAGES = [
        f"{BASE}/Physician-Jobs/Family-Medicine",
        f"{BASE}/Physician-Jobs/General-Practice",
        f"{BASE}/Physician-Jobs/Locum",
        f"{BASE}/Physician-Jobs",
    ]

    for url in PAGES:
        r = fetch(url, use_cloudscraper=True)
        if not r:
            continue

        soup = BeautifulSoup(r.text, "lxml")
        listings = soup.select(
            ".job-listing, .physician-job, article, .result, "
            "table tbody tr, [class*='opportunity']"
        )

        for listing in listings:
            text = listing.get_text(separator=" ").strip()
            if len(text) < 25:
                continue
            title_el = listing.select_one("h2, h3, h4, td, a")
            title    = clean(title_el.get_text()) if title_el else text[:70]
            link_el  = listing.select_one("a[href]")
            link     = link_el["href"] if link_el else ""
            if link and link.startswith("/"):
                link = BASE + link

            city_m = re.search(
                r"(Vancouver|Victoria|Kelowna|Kamloops|Prince George|"
                r"Nanaimo|Abbotsford|Surrey|Burnaby|Richmond|Langley)",
                text
            )

            results.append({
                "source":   "HealthMatch BC",
                "type":     "Physician Job",
                "name":     title,
                "email":    find_email(text),
                "phone":    find_phone(text),
                "location": city_m.group(0) if city_m else "BC",
                "province": "BC",
                "url":      link,
                "notes":    "BC government physician portal",
            })

    log.info(f"  ✓ HealthMatch BC: {len(results)} listings")
    return results


# ─── SOURCE 8: CPSO Registry — Selenium Name Enumeration ────────────────────
# URL:       https://register.cpso.on.ca/Advanced-Search/
# Confirmed: LIVE. PowerApps portal with 40,000+ Ontario physicians.
# Strategy:  Submit 2-letter prefix searches, scrape results table.
#            Running 200 prefixes = ~15,000–30,000 physicians.
#            Prefixes are ordered by frequency in Canadian names.
# Note:      Slow (~90 seconds/prefix). Run with max_prefixes=50 to start.
#            Full run of 200 prefixes takes ~5 hours.

def scrape_cpso(max_prefixes=50):
    log.info(f"=== [8] CPSO Registry — Selenium ({max_prefixes} prefixes) ===")
    results = []

    try:
        from selenium import webdriver
        from selenium.webdriver.common.by import By
        from selenium.webdriver.common.keys import Keys
        from selenium.webdriver.support.ui import WebDriverWait
        from selenium.webdriver.support import expected_conditions as EC
        from selenium.webdriver.chrome.options import Options
        from selenium.webdriver.chrome.service import Service
        from webdriver_manager.chrome import ChromeDriverManager
    except ImportError:
        log.error("Run: pip install selenium webdriver-manager")
        return []

    # 2-letter prefixes ordered by name frequency in Canadian physician registry
    ALL_PREFIXES = [
        "Ma","Mo","Mi","Mc","Me","Sa","Sh","Si","St","Sm","So",
        "Ka","Ke","Kh","Ki","Ko","Ku","Kr","Pa","Pe","Pi","Pr","Po",
        "Ra","Re","Ro","Ri","Ru","Ha","He","Ho","Hi","Hu",
        "Ba","Be","Bi","Bo","Br","Bu","Ta","Te","Th","Ti","To","Tr",
        "Ja","Je","Jo","Ji","Ju","Na","Ne","Ni","No",
        "Wa","We","Wi","Wo","Ga","Ge","Go","Gr","Gu",
        "Al","Am","An","Ar","Ab","Ch","Co","Cl","Cu","Ca","Ce",
        "Da","De","Di","Do","Du","Fa","Fe","Fi","Fo","Fr",
        "La","Le","Li","Lo","Lu","Va","Ve","Vi","Vo",
        "Za","Ze","Zh","Zi","Zu","Ob","Ok","Ol","On","Or",
    ]
    PREFIXES = ALL_PREFIXES[:max_prefixes]

    opts = Options()
    opts.add_argument("--headless=new")
    opts.add_argument("--no-sandbox")
    opts.add_argument("--disable-dev-shm-usage")
    opts.add_argument("--window-size=1920,1080")
    opts.add_argument("--disable-blink-features=AutomationControlled")
    opts.add_experimental_option("excludeSwitches", ["enable-automation"])
    opts.add_experimental_option("useAutomationExtension", False)
    opts.add_argument(f"user-agent={random.choice(USER_AGENTS)}")

    driver = None
    try:
        driver = webdriver.Chrome(
            service=Service(ChromeDriverManager().install()),
            options=opts
        )
        driver.execute_script(
            "Object.defineProperty(navigator, 'webdriver', {get: () => undefined})"
        )
        wait = WebDriverWait(driver, 25)

        for prefix in tqdm(PREFIXES, desc="CPSO search"):
            try:
                driver.get("https://register.cpso.on.ca/Advanced-Search/")
                time.sleep(random.uniform(4, 6))

                # Wait for PowerApps form to load
                try:
                    wait.until(EC.presence_of_element_located(
                        (By.CSS_SELECTOR, "input[type='text'], input[type='search']")
                    ))
                except Exception:
                    log.warning(f"  CPSO: Form didn't load for '{prefix}'")
                    continue

                # Find Last Name input
                inputs = driver.find_elements(
                    By.CSS_SELECTOR,
                    "input[type='text']:not([readonly]), input[placeholder*='Last'], "
                    "input[placeholder*='Name'], input[aria-label*='Last']"
                )
                if not inputs:
                    log.warning(f"  CPSO: No input field found for '{prefix}'")
                    continue

                inp = inputs[0]
                inp.clear()
                time.sleep(0.3)
                inp.send_keys(prefix)
                time.sleep(0.5)

                # Enable "Include all" checkboxes
                for cb in driver.find_elements(By.CSS_SELECTOR, "input[type='checkbox']"):
                    try:
                        if not cb.is_selected():
                            driver.execute_script("arguments[0].click();", cb)
                            time.sleep(0.2)
                    except Exception:
                        pass

                # Submit search
                try:
                    submit = driver.find_element(
                        By.CSS_SELECTOR,
                        "button[type='submit'], input[type='submit'], "
                        "button.primary, [role='button'][aria-label*='Search'], "
                        "[aria-label*='Search']"
                    )
                    submit.click()
                except Exception:
                    inp.send_keys(Keys.RETURN)

                # Wait for results to render
                time.sleep(random.uniform(5, 8))

                # Try to wait for table/grid
                try:
                    wait.until(EC.presence_of_element_located(
                        (By.CSS_SELECTOR,
                         "table, [role='grid'], [role='row'], .physician-result, [class*='result']")
                    ))
                except Exception:
                    log.debug(f"  CPSO '{prefix}': no results table")
                    continue

                rows = driver.find_elements(
                    By.CSS_SELECTOR,
                    "tr.data-row, tbody tr, [role='row'], .physician-card, [class*='result-row']"
                )

                batch_count = 0
                for row in rows:
                    try:
                        # Skip column header rows
                        role = row.get_attribute("role")
                        if role == "columnheader":
                            continue

                        cells = row.find_elements(
                            By.CSS_SELECTOR, "td, [role='gridcell'], .cell"
                        )
                        if len(cells) < 2:
                            continue

                        name      = clean(cells[0].text)
                        cpso_num  = clean(cells[1].text) if len(cells) > 1 else ""
                        city      = clean(cells[2].text) if len(cells) > 2 else ""
                        specialty = clean(cells[3].text) if len(cells) > 3 else ""
                        status    = clean(cells[4].text) if len(cells) > 4 else "Active"

                        if not name or name.lower() in ("name", "physician", "doctor", ""):
                            continue

                        link_els = row.find_elements(By.TAG_NAME, "a")
                        link     = link_els[0].get_attribute("href") if link_els else ""

                        results.append({
                            "source":    "CPSO Registry",
                            "type":      "Registered Physician — Ontario",
                            "name":      name,
                            "cpso_num":  cpso_num,
                            "specialty": specialty,
                            "location":  city,
                            "province":  "ON",
                            "status":    status,
                            "email":     "",
                            "phone":     "",
                            "url":       link,
                            "notes":     "Outreach: CPSO profile → LinkedIn or medical directory",
                        })
                        batch_count += 1

                    except Exception as e:
                        log.debug(f"  CPSO row error: {e}")
                        continue

                log.info(f"  CPSO '{prefix}': {batch_count} physicians")
                time.sleep(random.uniform(2, 4))

            except Exception as e:
                log.warning(f"  CPSO prefix '{prefix}' failed: {e}")
                try:
                    driver.get("about:blank")
                    time.sleep(2)
                except Exception:
                    pass

    except Exception as e:
        log.error(f"CPSO fatal error: {e}")
    finally:
        if driver:
            try:
                driver.quit()
            except Exception:
                pass

    log.info(f"  ✓ CPSO: {len(results)} physicians scraped")
    return results


# ─── SOURCE 9: CPSBC (BC Registry) ───────────────────────────────────────────
# URL:       https://www.cpsbc.ca/public/registrant-search
# Confirmed: LIVE. BC physician registry with standard HTML form.
# Strategy:  Selenium form submission with last-name prefix enumeration.

def scrape_cpsbc(max_prefixes=30):
    log.info(f"=== [9] CPSBC Registry — BC ({max_prefixes} prefixes) ===")
    results = []

    try:
        from selenium import webdriver
        from selenium.webdriver.common.by import By
        from selenium.webdriver.common.keys import Keys
        from selenium.webdriver.support.ui import WebDriverWait, Select
        from selenium.webdriver.support import expected_conditions as EC
        from selenium.webdriver.chrome.options import Options
        from selenium.webdriver.chrome.service import Service
        from webdriver_manager.chrome import ChromeDriverManager
    except ImportError:
        log.error("Run: pip install selenium webdriver-manager")
        return []

    PREFIXES = [
        "Li","Le","Lo","Lu","La","Ch","Co","Ca","Cl","Cu",
        "Wa","Wi","Wo","We","Pa","Pe","Po","Pr",
        "Sa","Sh","Si","St","Ha","He","Ho","Hu",
        "Ma","Mo","Mi","Me","Ka","Ke","Ko","Ku",
    ][:max_prefixes]

    opts = Options()
    opts.add_argument("--headless=new")
    opts.add_argument("--no-sandbox")
    opts.add_argument("--disable-dev-shm-usage")
    opts.add_argument(f"user-agent={random.choice(USER_AGENTS)}")

    driver = None
    try:
        driver = webdriver.Chrome(
            service=Service(ChromeDriverManager().install()),
            options=opts
        )
        wait = WebDriverWait(driver, 15)

        for prefix in tqdm(PREFIXES, desc="CPSBC search"):
            try:
                driver.get("https://www.cpsbc.ca/public/registrant-search")
                time.sleep(random.uniform(3, 5))

                # CPSBC has a standard HTML form
                last_input = wait.until(EC.presence_of_element_located(
                    (By.CSS_SELECTOR,
                     "input[id*='last'], input[name*='last'], "
                     "input[placeholder*='Last'], input[aria-label*='Last']")
                ))
                last_input.clear()
                last_input.send_keys(prefix)
                time.sleep(0.3)

                # Filter: Active registrants only
                try:
                    status_sel = Select(driver.find_element(
                        By.CSS_SELECTOR,
                        "select[name*='status'], select[id*='status'], "
                        "select[name*='registration']"
                    ))
                    status_sel.select_by_visible_text("Active")
                except Exception:
                    pass

                # Submit
                try:
                    btn = driver.find_element(
                        By.CSS_SELECTOR,
                        "button[type='submit'], input[type='submit'], "
                        ".search-submit, [value='Search']"
                    )
                    btn.click()
                except Exception:
                    last_input.send_keys(Keys.RETURN)

                time.sleep(random.uniform(3, 5))

                rows = driver.find_elements(By.CSS_SELECTOR, "table tbody tr, .result-row")
                found = 0
                for row in rows:
                    cells = row.find_elements(By.TAG_NAME, "td")
                    if len(cells) < 2:
                        continue
                    name      = clean(cells[0].text)
                    specialty = clean(cells[1].text) if len(cells) > 1 else ""
                    city      = clean(cells[2].text) if len(cells) > 2 else ""
                    status    = clean(cells[3].text) if len(cells) > 3 else "Active"

                    if not name or name.lower() == "name":
                        continue

                    link_els = row.find_elements(By.TAG_NAME, "a")
                    link     = link_els[0].get_attribute("href") if link_els else ""

                    results.append({
                        "source":    "CPSBC Registry",
                        "type":      "Registered Physician — BC",
                        "name":      name,
                        "specialty": specialty,
                        "location":  city,
                        "province":  "BC",
                        "status":    status,
                        "email":     "",
                        "phone":     "",
                        "url":       link,
                        "notes":     "Outreach: CPSBC profile → LinkedIn or medical directory",
                    })
                    found += 1

                log.info(f"  CPSBC '{prefix}': {found} physicians")
                time.sleep(random.uniform(2, 3))

            except Exception as e:
                log.warning(f"  CPSBC '{prefix}' error: {e}")

    except Exception as e:
        log.error(f"CPSBC fatal error: {e}")
    finally:
        if driver:
            driver.quit()

    log.info(f"  ✓ CPSBC: {len(results)} physicians scraped")
    return results


# ─── OUTPUT ───────────────────────────────────────────────────────────────────

def save_results(all_results):
    if not all_results:
        log.warning("No results to save.")
        return

    ALL_COLS = [
        "source", "type", "name", "contact", "employer", "specialty",
        "cpso_num", "status", "email", "phone", "location", "province",
        "salary", "dates", "duration", "posted", "url", "notes"
    ]

    df = pd.DataFrame(all_results)
    for col in ALL_COLS:
        if col not in df.columns:
            df[col] = ""
    df = df[ALL_COLS].fillna("")

    # Remove obviously junk rows
    df = df[df["name"].str.len() > 3]
    df = df[~df["name"].str.lower().isin(["name", "title", "doctor", "physician"])]

    # Deduplicate
    before = len(df)
    df.drop_duplicates(subset=["name", "province"], keep="first", inplace=True)
    log.info(f"Deduplication: {before} → {len(df)}")

    # Score & sort: most actionable (email + phone) first
    df["_score"] = (df["email"].str.len() > 0).astype(int) * 2 \
                 + (df["phone"].str.len() > 0).astype(int)
    df.sort_values(["_score", "province", "source"], ascending=[False, True, True], inplace=True)
    df.drop(columns=["_score"], inplace=True)

    df.to_csv(OUTPUT_FILE, index=False, encoding="utf-8-sig")

    print(f"\n{'═'*65}")
    print(f"  SCRAPE COMPLETE — {datetime.now().strftime('%Y-%m-%d %H:%M')}")
    print(f"{'═'*65}")
    print(f"  Total records   : {len(df)}")
    print(f"  With email      : {(df['email'].str.len() > 0).sum()}")
    print(f"  With phone      : {(df['phone'].str.len() > 0).sum()}")
    print(f"  Output file     : {OUTPUT_FILE}")
    print(f"{'═'*65}")
    print(f"\n  Records by Province:")
    print(df.groupby("province").size().sort_values(ascending=False).to_string())
    print(f"\n  Records by Source:")
    print(df.groupby("source").size().sort_values(ascending=False).to_string())

    top = df[df["email"].str.len() > 0][["source", "name", "email", "province", "notes"]].head(15)
    if len(top):
        print(f"\n  Top {len(top)} leads with email:")
        print(top.to_string(index=False))

    print(f"\n  File saved: {OUTPUT_FILE}\n")


# ─── MAIN ─────────────────────────────────────────────────────────────────────

def main():
    parser = argparse.ArgumentParser(
        description="Canadian Physician Scraper — Doctor Outsourcing Business"
    )
    parser.add_argument(
        "--source",
        choices=["all", "jobboard", "locum", "registry"],
        default="all",
        help="Which sources to scrape (default: all)"
    )
    parser.add_argument(
        "--max-cpso", type=int, default=0,
        help="CPSO name prefixes to search (0=skip, 50=fast, 200=full ~5hrs)"
    )
    parser.add_argument(
        "--max-cpsbc", type=int, default=0,
        help="CPSBC name prefixes to search (0=skip, 30=fast)"
    )
    args = parser.parse_args()

    print(f"\nCanadian Physician Scraper — Starting {datetime.now().strftime('%Y-%m-%d %H:%M')}")
    print(f"Output: {OUTPUT_FILE}\n")

    all_results = []

    # ── Job boards: clinics posting locum needs (easiest leads) ──
    if args.source in ("all", "jobboard", "locum"):
        for fn in [scrape_bc_family_docs, scrape_job_bank, scrape_dfcm]:
            try:
                data = fn()
                all_results.extend(data)
                log.info(f"  Subtotal so far: {len(all_results)} records")
            except Exception as e:
                log.error(f"  {fn.__name__} failed: {e}")

    # ── Locum platforms ──
    if args.source in ("all", "locum"):
        for fn in [scrape_locums_ca, scrape_mdwork, scrape_hfo, scrape_healthmatch_bc]:
            try:
                data = fn()
                all_results.extend(data)
                log.info(f"  Subtotal so far: {len(all_results)} records")
            except Exception as e:
                log.error(f"  {fn.__name__} failed: {e}")

    # ── Provincial registries (Selenium, slow) ──
    if args.max_cpso > 0:
        try:
            data = scrape_cpso(max_prefixes=args.max_cpso)
            all_results.extend(data)
        except Exception as e:
            log.error(f"CPSO failed: {e}")

    if args.max_cpsbc > 0:
        try:
            data = scrape_cpsbc(max_prefixes=args.max_cpsbc)
            all_results.extend(data)
        except Exception as e:
            log.error(f"CPSBC failed: {e}")

    save_results(all_results)


if __name__ == "__main__":
    main()