#!/usr/bin/env python3
"""
ArXiv PDF -> Markdown Test Harness Builder

Downloads 100 PDFs from arxiv.org and converts them to markdown using PyMuPDF4LLM.
Organizes them into a test harness structure:

    testdata/
    ├── inputs/                # original PDFs
    │   ├── 0001.pdf
    │   ├── 0002.pdf
    │   └── ...
    └── expected_outputs/      # converted markdown
        ├── 0001.md
        ├── 0002.md
        └── ...
"""

import os
import sys
import json
import time
import random
import logging
import hashlib
import argparse
import urllib.request
import urllib.error
import xml.etree.ElementTree as ET
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import datetime

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [%(levelname)s] %(message)s",
    handlers=[logging.StreamHandler()],
)
log = logging.getLogger(__name__)

# --- Configuration ---
ARXIV_API_URL = "http://export.arxiv.org/api/query"
ARXIV_PDF_BASE = "https://arxiv.org/pdf/"
TOTAL_PAPERS = 100
BATCH_SIZE = 100  # arxiv API max results per request
DOWNLOAD_WORKERS = 4
CONVERT_WORKERS = 2
RETRY_LIMIT = 3
RETRY_DELAY = 5  # seconds
API_DELAY = 3  # seconds between API calls (be polite)
DOWNLOAD_DELAY = 1  # seconds between downloads

# Categories to sample from for diversity
CATEGORIES = [
    "cs.AI",
    "cs.CL",
    "cs.CV",
    "cs.LG",
    "cs.SE",
    "math.ST",
    "physics.comp-ph",
    "stat.ML",
    "cs.DB",
    "cs.DC",
]


def fetch_arxiv_ids(category: str, start: int, max_results: int) -> list[dict]:
    """Fetch paper metadata from arxiv API."""
    params = (
        f"search_query=cat:{category}"
        f"&start={start}"
        f"&max_results={max_results}"
        f"&sortBy=submittedDate"
        f"&sortOrder=descending"
    )
    url = f"{ARXIV_API_URL}?{params}"
    log.info(f"Querying arxiv API: cat={category}, start={start}, max={max_results}")

    for attempt in range(RETRY_LIMIT):
        try:
            req = urllib.request.Request(url, headers={"User-Agent": "TestHarnessBuilder/1.0"})
            with urllib.request.urlopen(req, timeout=30) as resp:
                data = resp.read()
            break
        except (urllib.error.URLError, TimeoutError) as e:
            log.warning(f"API attempt {attempt+1} failed: {e}")
            if attempt < RETRY_LIMIT - 1:
                time.sleep(RETRY_DELAY * (attempt + 1))
            else:
                raise

    root = ET.fromstring(data)
    ns = {"atom": "http://www.w3.org/2005/Atom"}

    papers = []
    for entry in root.findall("atom:entry", ns):
        arxiv_id_full = entry.find("atom:id", ns).text.strip()
        # Extract ID like "2401.12345" from full URL
        arxiv_id = arxiv_id_full.split("/abs/")[-1]
        # Remove version suffix for PDF URL
        arxiv_id_base = arxiv_id.split("v")[0] if "v" in arxiv_id else arxiv_id

        title = entry.find("atom:title", ns).text.strip().replace("\n", " ")
        summary = entry.find("atom:summary", ns).text.strip()[:200]

        cats = [c.attrib["term"] for c in entry.findall("atom:category", ns)]
        published = entry.find("atom:published", ns).text.strip()

        papers.append({
            "arxiv_id": arxiv_id,
            "arxiv_id_base": arxiv_id_base,
            "title": title,
            "categories": cats,
            "published": published,
            "summary": summary,
        })

    log.info(f"  Got {len(papers)} papers from {category}")
    return papers


def collect_paper_ids(total: int) -> list[dict]:
    """Collect paper metadata across multiple categories."""
    per_category = total // len(CATEGORIES)
    remainder = total % len(CATEGORIES)
    all_papers = []
    seen_ids = set()

    for i, cat in enumerate(CATEGORIES):
        needed = per_category + (1 if i < remainder else 0)
        # Fetch extra to account for duplicates
        fetch_count = min(needed + 20, BATCH_SIZE)
        start = 0
        cat_papers = []

        while len(cat_papers) < needed:
            try:
                batch = fetch_arxiv_ids(cat, start, fetch_count)
            except Exception as e:
                log.error(f"Failed to fetch from {cat}: {e}")
                break

            if not batch:
                break

            for p in batch:
                if p["arxiv_id_base"] not in seen_ids:
                    seen_ids.add(p["arxiv_id_base"])
                    cat_papers.append(p)
                    if len(cat_papers) >= needed:
                        break

            start += fetch_count
            time.sleep(API_DELAY)

        all_papers.extend(cat_papers)
        log.info(f"Collected {len(cat_papers)} unique papers from {cat}")

    # Trim to exact total
    all_papers = all_papers[:total]
    log.info(f"Total unique papers collected: {len(all_papers)}")
    return all_papers


def download_pdf(paper: dict, output_dir: Path, index: int) -> dict | None:
    """Download a single PDF from arxiv."""
    filename = f"{index:04d}.pdf"
    filepath = output_dir / filename
    pdf_url = f"{ARXIV_PDF_BASE}{paper['arxiv_id_base']}.pdf"

    for attempt in range(RETRY_LIMIT):
        try:
            req = urllib.request.Request(pdf_url, headers={
                "User-Agent": "TestHarnessBuilder/1.0 (academic research tool building)"
            })
            with urllib.request.urlopen(req, timeout=60) as resp:
                content = resp.read()

            # Validate it's actually a PDF
            if not content[:5] == b"%PDF-":
                log.warning(f"  [{index:04d}] Not a valid PDF from {pdf_url}")
                return None

            filepath.write_bytes(content)
            size = len(content)

            log.info(f"  [{index:04d}] Downloaded {paper['arxiv_id_base']} ({size:,} bytes)")
            return {
                "index": index,
                "filename": filename,
                "arxiv_id_base": paper["arxiv_id_base"],
                "title": paper["title"],
            }

        except Exception as e:
            log.warning(f"  [{index:04d}] Download attempt {attempt+1} failed: {e}")
            if attempt < RETRY_LIMIT - 1:
                time.sleep(RETRY_DELAY * (attempt + 1))

    log.error(f"  [{index:04d}] Failed to download {paper['arxiv_id_base']}")
    return None


def download_all_pdfs(papers: list[dict], input_dir: Path) -> list[dict]:
    """Download all PDFs with rate limiting."""
    results = []

    for i, paper in enumerate(papers):
        result = download_pdf(paper, input_dir, i + 1)
        if result:
            results.append(result)
        # Rate limit: be polite to arxiv
        time.sleep(DOWNLOAD_DELAY)

        if (i + 1) % 50 == 0:
            log.info(f"Progress: {i+1}/{len(papers)} downloaded, {len(results)} successful")

    return results


def convert_pdf_to_markdown(entry: dict, input_dir: Path, output_dir: Path) -> bool:
    """Convert a single PDF to markdown using PyMuPDF4LLM."""
    import pymupdf4llm

    idx = entry["index"]
    pdf_path = input_dir / entry["filename"]
    md_filename = f"{idx:04d}.md"
    md_path = output_dir / md_filename

    try:
        md_content = pymupdf4llm.to_markdown(str(pdf_path))

        md_path.write_text(md_content, encoding="utf-8")
        log.info(f"  [{idx:04d}] Converted -> {md_filename} ({len(md_content):,} chars)")
        return True

    except Exception as e:
        log.error(f"  [{idx:04d}] Conversion failed: {e}")
        return False


def convert_all(downloaded: list[dict], input_dir: Path, output_dir: Path) -> tuple[int, int]:
    """Convert all PDFs to markdown. Returns (success_count, fail_count)."""
    success = 0
    failed = 0
    for i, entry in enumerate(downloaded):
        if convert_pdf_to_markdown(entry, input_dir, output_dir):
            success += 1
        else:
            failed += 1
        if (i + 1) % 50 == 0:
            log.info(f"Conversion progress: {i+1}/{len(downloaded)}")
    return success, failed


def main():
    parser = argparse.ArgumentParser(description="Build arxiv PDF->Markdown test harness")
    parser.add_argument("--output", "-o", default="testdata", help="Output directory")
    parser.add_argument("--count", "-n", type=int, default=TOTAL_PAPERS, help="Number of PDFs")
    args = parser.parse_args()

    base_dir = Path(args.output)
    input_dir = base_dir / "inputs"
    output_dir = base_dir / "expected_outputs"

    input_dir.mkdir(parents=True, exist_ok=True)
    output_dir.mkdir(parents=True, exist_ok=True)

    log.info(f"=== ArXiv Test Harness Builder ===")
    log.info(f"Target: {args.count} papers -> {base_dir}")

    # Step 1: Collect paper IDs
    log.info("Step 1: Collecting paper IDs from arxiv API...")
    papers = collect_paper_ids(args.count)
    if not papers:
        log.error("No papers found. Exiting.")
        sys.exit(1)

    # Step 2: Download PDFs
    log.info(f"Step 2: Downloading {len(papers)} PDFs...")
    downloaded = download_all_pdfs(papers, input_dir)
    log.info(f"Downloaded {len(downloaded)} PDFs successfully")

    # Step 3: Convert to markdown
    log.info(f"Step 3: Converting {len(downloaded)} PDFs to markdown...")
    success, failed = convert_all(downloaded, input_dir, output_dir)

    log.info("=== Summary ===")
    log.info(f"  Downloaded: {len(downloaded)}")
    log.info(f"  Converted:  {success}")
    log.info(f"  Failed:     {failed}")
    log.info(f"  Inputs:     {input_dir}/")
    log.info(f"  Outputs:    {output_dir}/")


if __name__ == "__main__":
    main()
