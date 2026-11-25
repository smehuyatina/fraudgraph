import unittest

import numpy as np

from evaluate import features, split_at


def sample(identifier, timestamp):
    return {
        "id": identifier, "sender": "a", "receiver": "b", "amount_minor": 200,
        "timestamp": timestamp, "currency": "USD", "status": "settled",
        "source_country": "US", "destination_country": "US",
    }


class FeaturesTest(unittest.TestCase):
    def test_same_timestamp_and_future_do_not_change_prior_features(self):
        first = sample("a", "2025-01-01T00:00:00Z")
        same = sample("b", "2025-01-01T00:00:00Z")
        future = sample("c", "2025-01-01T00:00:01Z")
        alone = features([first])[0]
        enriched, ids, times, _ = features([future, same, first])
        self.assertEqual(ids, ["a", "b", "c"])
        np.testing.assert_array_equal(enriched[:2], np.repeat(alone, 2, axis=0))
        self.assertEqual(enriched[2, 3], 2)
        self.assertEqual(split_at(times, .5), 0)


if __name__ == "__main__":
    unittest.main()
