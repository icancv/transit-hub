# Sub2API usage statistics fallback

The dashboard statistics endpoint remains the first choice. When that request fails, the client makes one request to `/api/v1/usage/stats` for `period=today` in the shared business timezone. HTTP 401 responses follow the regular authentication flow.

The daily result uses `total_actual_cost`, then `actual_cost`. Zero is a valid amount. A missing or invalid amount fails the sync. Daily totals never serve as lifetime spending when estimating historical recharge. The account and group requests stay unchanged. No per-site configuration or database migration is required for the fallback.
