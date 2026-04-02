from locust import FastHttpUser, task

class RateLimiterAttack(FastHttpUser):
    # No wait_time configured to achieve maximum autonomous throughput
    
    @task
    def test_resource(self):
        # We perform a GET and manually catch the response to evaluate our rate limiter SLA
        with self.client.get("/api/v1/resource", catch_response=True) as response:
            if response.status_code == 200:
                response.success()
                
                # Dynamically rewriting the metric name so the Dashboard groups 200s entirely separately
                if hasattr(response, "request_meta"):
                    response.request_meta["name"] = "Accepted (200)"
                    
            elif response.status_code == 429:
                # 429s are a SUCCESSFUL test of the middleware doing its job.
                response.success()
                
                # Separating this into its own dashboard track
                if hasattr(response, "request_meta"):
                    response.request_meta["name"] = "Throttled (429)"
                    
            else:
                # We log actual server dropouts, panics, or unhandled errors as absolute failures.
                response.failure(f"Unexpected HTTP Dropout: Status {response.status_code}")
                
                if hasattr(response, "request_meta"):
                    response.request_meta["name"] = f"Failed ({response.status_code})"
