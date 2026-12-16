Infrastructure

Acceptance Criteria
- [ ] Create a dedicated Classic Queue.
- [ ] Configure the queue as non-durable.
- [ ] Use non-persistent messages.
- [ ] Disable publisher confirms for progress publishing.
- [ ] Enable automatic consumer acknowledgement.
- [ ] Configure message TTL and maximum queue length.
- [ ] Configure drop-head overflow behavior.
Go Worker
2. Implement Progress Message Publishing
Description

Implement progress message publishing using the existing RabbitMQ connection.

Acceptance Criteria
- [ ] Define a minimal progress message containing the completed segment count (c).
- [ ] Include the Job ID in the AMQP correlation_id property.
- [ ] Reuse the existing RabbitMQ connection.
- [ ] Do not introduce additional messaging infrastructure.
3. Implement HLS Segment Counting
Description

Track the number of completed HLS segments during FFmpeg processing.

Acceptance Criteria
- [ ] Check the output directory every 500 ms.
- [ ] Identify completed and usable HLS segments.
- [ ] Count segments starting from 1.
- [ ] Detect multiple newly completed segments between polling intervals.
- [ ] Avoid counting incomplete or temporary files.
- [ ] Publish progress only when the segment count changes.
4. Integrate Progress Publishing into Media Processing
Description

Integrate progress reporting into the existing media processing workflow.

Acceptance Criteria
- [ ] Start progress monitoring when processing begins.
- [ ] Publish updates through the dedicated RabbitMQ queue.
- [ ] Stop progress monitoring when processing finishes.
- [ ] Keep final processing status messages separate from progress updates.
- [ ] Do not make streamability decisions in the Worker.
Java API
5. Implement Progress Message Consumer
Description

Create a RabbitMQ consumer responsible for receiving media processing progress updates.

Acceptance Criteria
- [ ] Consume messages from the progress queue.
- [ ] Extract the Job ID from correlation_id.
- [ ] Deserialize the segment count.
- [ ] Ignore invalid messages.
- [ ] Handle messages arriving after job completion.
6. Implement Redis Progress State Management
Description

Store temporary media processing progress state in Redis.

Acceptance Criteria
- [ ] Create the progress state when the first valid message arrives.
- [ ] Check the database if no Redis state exists.
- [ ] Accept progress only for jobs currently in PROCESSING state.
- [ ] Refresh the Redis TTL on every valid update.
- [ ] Set the inactivity TTL to 20 minutes.
- [ ] Remove progress state when the final processing status is received.
- [ ] Prevent late progress messages from recreating completed states.
7. Implement Streamability Calculation
Description

Determine when a media file becomes available for streaming based on completed HLS segments.

Acceptance Criteria
- [ ] Use the completed segment count received from the Worker.
- [ ] Use 6 seconds as the configured segment duration.
- [ ] Mark media as streamable after 20 completed segments.
- [ ] Keep streamability decisions inside the API.
- [ ] Update streamability state only once per processing job.
8. Implement Progress WebSocket Events
Description

Broadcast media processing updates to connected Console clients.

Acceptance Criteria
- [ ] Publish progress updates through WebSocket.
- [ ] Include Job ID, completed segment count and calculated percentage.
- [ ] Include streamability status.
- [ ] Broadcast only updated states.
- [ ] Support multiple simultaneous processing jobs.
Console
9. Implement Media Processing Progress UI
Description

Display real-time media processing progress and streaming availability.

Acceptance Criteria
- [ ] Subscribe to progress WebSocket events.
- [ ] Display a progress bar for each processing media item.
- [ ] Display the calculated percentage.
- [ ] Indicate when media becomes streamable.
- [ ] Allow playback once the API reports streamability.
- [ ] Handle WebSocket reconnections.
Testing
10. Add Progress Monitoring Tests
Description

Verify progress reporting, Redis state management and streamability calculation.

Acceptance Criteria
- [ ] Test HLS segment counting.
- [ ] Test progress message publishing and consumption.
- [ ] Test the 20-segment streamability threshold.
- [ ] Test Redis TTL expiration.
- [ ] Test late progress messages after job completion.
- [ ] Test retry and error scenarios.
- [ ] Test multiple concurrent processing jobs.
- [ ] Test WebSocket progress broadcasting.