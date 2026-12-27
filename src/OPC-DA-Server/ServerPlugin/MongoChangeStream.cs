/*
 * OPC-DA Server Driver for {json:scada}
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * MongoDB Change Stream watcher — mirrors iec104server/MongoChangeStream.cs pattern.
 * Watches realtimeData for updates filtered by group1 in connection.topics[],
 * then calls SetItemValue() on the Technosoftware generic server cache.
 */

using System;
using System.Collections.Concurrent;
using System.Linq;
using System.Threading;
using MongoDB.Bson;
using MongoDB.Driver;

namespace ServerPlugin
{
    /// <summary>
    /// Queued update: tag name + new value + quality + timestamp
    /// </summary>
    internal class TagUpdate
    {
        public string Tag      { get; set; }
        public object Value    { get; set; }
        public short  Quality  { get; set; }
        public DateTime Time   { get; set; }
    }

    /// <summary>
    /// Runs a MongoDB change-stream loop that enqueues tag value updates.
    /// The ClassicNodeManager dequeues and applies them via SetItemValue().
    /// </summary>
    internal static class MongoChangeStream
    {
        // Queue filled by change-stream thread, drained by the apply thread
        public static readonly ConcurrentQueue<TagUpdate> UpdateQueue
            = new ConcurrentQueue<TagUpdate>();

        private static volatile bool _running = false;
        private static Thread _csThread;
        private static Thread _applyThread;

        public static void Start(
            JSONSCADAConfig cfg,
            string[] topics,
            CancellationToken ct,
            Action<string, object, short, DateTime> applyFn,   // SetItemValue wrapper
            Func<string, bool> hasTag,                         // tagHandles_.ContainsKey
            Func<string, object, object> convertFn)            // ConvertToVariant(RtDataItem)
        {
            _running = true;

            // --- Thread 1: change-stream reader ---
            _csThread = new Thread(() => ChangeStreamLoop(cfg, topics, ct, convertFn))
            {
                Name = "OpcDa-MongoCS",
                IsBackground = true
            };
            _csThread.Start();

            // --- Thread 2: queue consumer (calls SetItemValue on GenSrv thread boundary) ---
            _applyThread = new Thread(() => ApplyLoop(ct, applyFn, hasTag))
            {
                Name = "OpcDa-Apply",
                IsBackground = true
            };
            _applyThread.Start();
        }

        public static void Stop()
        {
            _running = false;
        }

        // -----------------------------------------------------------------------
        // Change-stream reader loop
        // -----------------------------------------------------------------------
        private static void ChangeStreamLoop(
            JSONSCADAConfig cfg,
            string[] topics,
            CancellationToken ct,
            Func<string, object, object> convertFn)
        {
            while (!ct.IsCancellationRequested)
            {
                try
                {
                    var client = ConfigLoader.ConnectMongo(cfg);
                    var db     = client.GetDatabase(cfg.mongoDatabaseName);
                    var col    = db.GetCollection<RtDataItem>("realtimeData");

                    // Verify connectivity
                    db.RunCommand<BsonDocument>(new BsonDocument("ping", 1));
                    Log("MongoDB ChangeStream - Connected, watching for updates...");

                    var pipeline = BuildPipeline(topics);
                    var opts = new ChangeStreamOptions
                    {
                        FullDocument = ChangeStreamFullDocumentOption.UpdateLookup
                    };

                    using (var cursor = col.Watch(pipeline, opts, ct))
                    {
                        foreach (var change in cursor.ToEnumerable(ct))
                        {
                            if (change.OperationType != ChangeStreamOperationType.Update &&
                                change.OperationType != ChangeStreamOperationType.Replace)
                                continue;

                            var doc = change.FullDocument;
                            if (doc == null) continue;
                            ApplyUpdatedFields(doc, change.UpdateDescription?.UpdatedFields);

                            var newVal  = convertFn(doc.tag, doc);
                            short qual  = QualityOf(doc);
                            DateTime ts = DateTime.UtcNow;
                            try
                            {
                                if (doc.timeTagAtSource != null)
                                    ts = ((DateTime)doc.timeTagAtSource).ToUniversalTime();
                            }
                            catch { }

                            UpdateQueue.Enqueue(new TagUpdate
                            {
                                Tag     = doc.tag,
                                Value   = newVal,
                                Quality = qual,
                                Time    = ts
                            });
                        }
                    }
                }
                catch (OperationCanceledException)
                {
                    break;
                }
                catch (Exception ex)
                {
                    Log("ChangeStream error: " + ex.Message);
                    if (!ct.IsCancellationRequested)
                        Thread.Sleep(3000);
                }
            }
            Log("ChangeStream loop exited.");
        }

        // The OPC DA quality of a point. Of a value substituted by the
        // operator the source's flags say nothing. A frozen analog stays Good.
        public static short QualityOf(RtDataItem doc)
        {
            bool substituted = doc.substituted?.ToBoolean() == true;
            bool blocked     = !substituted && doc.blockedAtSource?.ToBoolean() == true;
            bool notTopical  = !substituted && doc.notTopicalAtSource?.ToBoolean() == true;

            if (doc.invalid?.ToBoolean() == true)
            {
                if (blocked)    return (short)DaQualityBits.BadOutOfService; // scan off, blocked
                if (notTopical) return (short)DaQualityBits.BadLastKnownValue;
                return (short)DaQualityBits.Bad;
            }
            if (substituted || doc.substitutedAtSource?.ToBoolean() == true)
                return (short)DaQualityBits.GoodLocalOverride;
            if (doc.overflow?.ToBoolean() == true)  return (short)DaQualityBits.UncertainEuExceeded;
            if (doc.transient?.ToBoolean() == true) return (short)DaQualityBits.Uncertain;
            if (blocked || notTopical) return (short)DaQualityBits.UncertainLastUsableValue;
            return (short)DaQualityBits.Good;
        }

        // The fields an update wrote, over the looked-up document: that one is
        // the point when the event is read, so two writes a few milliseconds
        // apart would both show the second value.
        private static void ApplyUpdatedFields(RtDataItem doc, BsonDocument set)
        {
            if (set == null) return;
            BsonValue v;
            if (set.TryGetValue("value", out v) && (v.IsNumeric || v.IsBoolean))
                doc.value = new BsonDouble(v.ToDouble());
            if (set.TryGetValue("valueString", out v) && v.IsString)
                doc.valueString = v.AsString;
            if (set.TryGetValue("invalid", out v) && v.IsBoolean)
                doc.invalid = v.AsBoolean;
            if (set.TryGetValue("substituted", out v) && v.IsBoolean)
                doc.substituted = v.AsBoolean;
            if (set.TryGetValue("overflow", out v) && v.IsBoolean)
                doc.overflow = v.AsBoolean;
            if (set.TryGetValue("transient", out v) && v.IsBoolean)
                doc.transient = v.AsBoolean;
            if (set.TryGetValue("notTopicalAtSource", out v) && v.IsBoolean)
                doc.notTopicalAtSource = v.AsBoolean;
            if (set.TryGetValue("substitutedAtSource", out v) && v.IsBoolean)
                doc.substitutedAtSource = v.AsBoolean;
            if (set.TryGetValue("blockedAtSource", out v) && v.IsBoolean)
                doc.blockedAtSource = v.AsBoolean;
            if (set.TryGetValue("timeTagAtSource", out v))
                doc.timeTagAtSource = v.IsValidDateTime ? new BsonDateTime(v.ToUniversalTime()) : null;
        }

        // -----------------------------------------------------------------------
        // Queue consumer: drain updates and call SetItemValue
        // -----------------------------------------------------------------------
        private static void ApplyLoop(
            CancellationToken ct,
            Action<string, object, short, DateTime> applyFn,
            Func<string, bool> hasTag)
        {
            while (!ct.IsCancellationRequested)
            {
                bool didWork = false;
                while (UpdateQueue.TryDequeue(out TagUpdate upd))
                {
                    didWork = true;
                    try
                    {
                        if (hasTag(upd.Tag))
                            applyFn(upd.Tag, upd.Value, upd.Quality, upd.Time);
                    }
                    catch (Exception ex)
                    {
                        Log("Apply error for tag " + upd.Tag + ": " + ex.Message);
                    }
                }
                if (!didWork)
                    Thread.Sleep(50);
            }
            Log("Apply loop exited.");
        }

        // -----------------------------------------------------------------------
        // Build change-stream pipeline — mirrors OPC-UA-Server csPipeline
        // Filters:
        //   - operationType == update  AND NOT sourceDataUpdate field  AND group1 in topics
        //   - OR operationType == replace
        // Two $match stages with the same result as one $or: the first does not
        // reference fullDocument, so MongoDB applies it before the updateLookup
        // and skips the document read for raw driver writes; only the group1
        // filter needs the looked-up document.
        // -----------------------------------------------------------------------
        private static PipelineDefinition<ChangeStreamDocument<RtDataItem>, ChangeStreamDocument<RtDataItem>>
            BuildPipeline(string[] topics)
        {
            // Build group1 $in filter clause
            string group1Filter = topics != null && topics.Length > 0
                ? "{ 'fullDocument.group1': { $in: [" +
                  string.Join(",", topics.Select(t => $"\"{EscapeJson(t)}\"")) +
                  "] } }"
                : "{ 'fullDocument.group1': { $exists: true } }";

            const string eventFilter = @"{
                $or: [
                    { $and: [
                        { 'updateDescription.updatedFields.sourceDataUpdate': { $exists: false } },
                        { 'documentKey._id': { $nin: [-2, -1] } },
                        { operationType: 'update' }
                    ]},
                    { operationType: 'replace' }
                ]
            }";

            string documentFilter = $@"{{
                $or: [
                    {group1Filter},
                    {{ operationType: 'replace' }}
                ]
            }}";

            return new EmptyPipelineDefinition<ChangeStreamDocument<RtDataItem>>()
                .Match(eventFilter)
                .Match(documentFilter);
        }

        private static string EscapeJson(string s)
            => s?.Replace("\\", "\\\\").Replace("\"", "\\\"") ?? "";

        private static void Log(string msg)
            => Console.WriteLine($"[{DateTime.Now:o}] {msg}");
    }
}
