FROM skyallinott/f1_api@sha256:a8022d2369767e52f817bb947d4b5fa1fb962d0f12546c6856ff572906ec48d6

# Upstream's temporary 2026 offsets now select stale race metadata.
RUN sed -i '/if datetime.now().year == 2026 and i in (4, 5):/,+1d; /# Handle issues in 2026 calendar due to race cancellations/,+2d' /app/API_Endpoints/current_race_cleaner.py
