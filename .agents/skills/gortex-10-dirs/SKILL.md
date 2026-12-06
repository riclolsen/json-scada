---
name: gortex-10-dirs
description: "Work in the . +10 dirs area — 969 symbols across 84 files (93% cohesion)"
---

# . +10 dirs

969 symbols | 84 files | 93% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:bson.ObjectId`
- `external-call::dep:defusedxml.ElementTree.fromstring`
- `external-call::dep:mongomock.gridfs`
- `external-call::dep:odf.opendocument.OpenDocumentSpreadsheet`
- `external-call::dep:odf.table.Table`
- `external-call::dep:odf.table.TableCell`
- `external-call::dep:odf.table.TableRow`
- `external-call::dep:odf.teletype.addTextToElement`
- `external-call::dep:odf.text.P`
- `external-call::dep:openpyxl.Workbook`
- `external-call::dep:openpyxl.cell.WriteOnlyCell`
- `external-call::dep:openpyxl.load_workbook`
- `external-call::dep:pandapower.estimation`
- `external-call::dep:pymongo.MongoClient`
- `external-call::dep:pymongo.UpdateOne`
- `external-call::dep:pypowsybl.loadflow`
- `external-call::dep:pypowsybl.network`
- `external-call::dep:pypowsybl.security`
- `external-call::dep:scipy.stats.chi2`
- `external-call::dep:tkinter.colorchooser`
- `external-call::stdlib:gridfs`
- `external-call::stdlib:mimetypes`
- `external-call::stdlib:mongomock`
- `external-call::stdlib:numpy`
- `external-call::stdlib:pandapower`
- `external-call::stdlib:pandas`
- `external-call::stdlib:pytest`
- `external-call::stdlib:statistics`
- `external-call::stdlib:unicodedata`
- `src/cim-ems/cim_ems/__main__.py`
- `src/cim-ems/cim_ems/api.py`
- `src/cim-ems/cim_ems/bindings/catalog.py`
- `src/cim-ems/cim_ems/bindings/model.py`
- `src/cim-ems/cim_ems/bindings/proposal.py`
- `src/cim-ems/cim_ems/bindings/store.py`
- `src/cim-ems/cim_ems/cache.py`
- `src/cim-ems/cim_ems/config.py`
- `src/cim-ems/cim_ems/contingency.py`
- `src/cim-ems/cim_ems/cycle.py`
- `src/cim-ems/cim_ems/demo.py`
- `src/cim-ems/cim_ems/demo_field.py`
- `src/cim-ems/cim_ems/diagrams/generate.py`
- `src/cim-ems/cim_ems/diagrams/sld.py`
- `src/cim-ems/cim_ems/estimation/adapter.py`
- `src/cim-ems/cim_ems/estimation/synthetic.py`
- `src/cim-ems/cim_ems/estimation/transfer.py`
- `src/cim-ems/cim_ems/export.py`
- `src/cim-ems/cim_ems/models/importer.py`
- `src/cim-ems/cim_ems/models/store.py`
- `src/cim-ems/cim_ems/mongo.py`
- `src/cim-ems/cim_ems/publish.py`
- `src/cim-ems/cim_ems/redundancy.py`
- `src/cim-ems/cim_ems/results.py`
- `src/cim-ems/cim_ems/snapshot.py`
- `src/cim-ems/cim_ems/synthetic.py`
- `src/cim-ems/cim_ems/topology.py`
- `src/cim-ems/tests/integration/test_conformity.py`
- `src/cim-ems/tests/integration/test_cycle_estimation.py`
- `src/cim-ems/tests/integration/test_driver_e2e.py`
- `src/cim-ems/tests/integration/test_estimation.py`
- `src/cim-ems/tests/integration/test_replay.py`
- `src/cim-ems/tests/unit/test_analog_proposal.py`
- `src/cim-ems/tests/unit/test_api.py`
- `src/cim-ems/tests/unit/test_bindings_snapshot_topology.py`
- `src/cim-ems/tests/unit/test_cache.py`
- `src/cim-ems/tests/unit/test_contingency.py`
- `src/cim-ems/tests/unit/test_demo.py`
- `src/cim-ems/tests/unit/test_diagrams.py`
- `src/cim-ems/tests/unit/test_model_exchange.py`
- `src/cim-ems/tests/unit/test_results_publish.py`
- `src/cim-ems/tests/unit/test_store_redundancy.py`
- `src/cim-ems/tools/bindings_admin.py`
- `src/cim-ems/tools/build_demo.py`
- `src/cim-ems/tools/fetch_test_models.py`
- `src/cim-ems/tools/gen_displays.py`
- `src/cim-ems/tools/import_model.py`
- `src/cim-ems/tools/model_admin.py`
- `src/cim-ems/tools/replay.py`
- `src/inkscape-extension/scada.py`
- `src/jscli/jscli/cli.py`
- `src/jscli/jscli/formats.py`
- `src/jscli/jscli/http.py`
- `src/jscli/jscli/shortcuts.py`

## Key Files

| File | Symbols |
|------|---------|
| `` | sub, hashlib, random, StringIO, keys, ... |
| `external-call::dep:bson.ObjectId` | bson.ObjectId |
| `external-call::dep:defusedxml.ElementTree.fromstring` | defusedxml.ElementTree.fromstring |
| `external-call::dep:mongomock.gridfs` | mongomock.gridfs |
| `external-call::dep:odf.opendocument.OpenDocumentSpreadsheet` | odf.opendocument.OpenDocumentSpreadsheet |
| `external-call::dep:odf.table.Table` | odf.table.Table |
| `external-call::dep:odf.table.TableCell` | odf.table.TableCell |
| `external-call::dep:odf.table.TableRow` | odf.table.TableRow |
| `external-call::dep:odf.teletype.addTextToElement` | odf.teletype.addTextToElement |
| `external-call::dep:odf.text.P` | odf.text.P |
| `external-call::dep:openpyxl.Workbook` | openpyxl.Workbook |
| `external-call::dep:openpyxl.cell.WriteOnlyCell` | openpyxl.cell.WriteOnlyCell |
| `external-call::dep:openpyxl.load_workbook` | openpyxl.load_workbook |
| `external-call::dep:pandapower.estimation` | pandapower.estimation |
| `external-call::dep:pymongo.MongoClient` | pymongo.MongoClient |
| `external-call::dep:pymongo.UpdateOne` | pymongo.UpdateOne |
| `external-call::dep:pypowsybl.loadflow` | pypowsybl.loadflow |
| `external-call::dep:pypowsybl.network` | pypowsybl.network |
| `external-call::dep:pypowsybl.security` | pypowsybl.security |
| `external-call::dep:scipy.stats.chi2` | scipy.stats.chi2 |
| `external-call::dep:tkinter.colorchooser` | tkinter.colorchooser |
| `external-call::stdlib:gridfs` | gridfs |
| `external-call::stdlib:mimetypes` | mimetypes |
| `external-call::stdlib:mongomock` | mongomock |
| `external-call::stdlib:numpy` | numpy |
| `external-call::stdlib:pandapower` | pandapower |
| `external-call::stdlib:pandas` | pandas |
| `external-call::stdlib:pytest` | pytest |
| `external-call::stdlib:statistics` | statistics |
| `external-call::stdlib:unicodedata` | unicodedata |
| `src/cim-ems/cim_ems/__main__.py` | node, argv, build_cycle, db, conn, ... |
| `src/cim-ems/cim_ems/api.py` | _model_id, do_rollback, req, do_activate, fx, ... |
| `src/cim-ems/cim_ems/bindings/catalog.py` | vl_name, net, vl, kv, v, ... |
| `src/cim-ems/cim_ems/bindings/model.py` | path, read_csv, validate |
| `src/cim-ems/cim_ems/bindings/proposal.py` | part_regex, sub_of, vl_name, text, net, ... |
| `src/cim-ems/cim_ems/bindings/store.py` | user, save_revision, approved_only, model_id, revision, ... |
| `src/cim-ems/cim_ems/cache.py` | pipeline, _run, stop, ids |
| `src/cim-ems/cim_ems/config.py` | load_main_config, MainConfig, path, parse_args, argv |
| `src/cim-ems/cim_ems/contingency.py` | to_result_values, Outcome, doc, _worst_loading, net, ... |
| `src/cim-ems/cim_ems/cycle.py` | res, status, _ca_sys, snap, _se_sys, ... |
| `src/cim-ems/cim_ems/demo.py` | quantity, s, value, FieldPoint, net, ... |
| `src/cim-ems/cim_ems/demo_field.py` | now, db, net, poll_commands, source_update, ... |
| `src/cim-ems/cim_ems/diagrams/generate.py` | only, side, bus_ref, bindings, connection, ... |
| `src/cim-ems/cim_ems/diagrams/sld.py` | bus_ref, svg_id, decode_id, _vis, convert, ... |
| `src/cim-ems/cim_ems/estimation/adapter.py` | tr, Residual, alpha, _set_measurements, Measurement, ... |
| `src/cim-ems/cim_ems/estimation/synthetic.py` | mk, side, sigma_pq_mva, from_load_flow, noise, ... |
| `src/cim-ems/cim_ems/estimation/transfer.py` | v_kv, default, y, slack_of, init, ... |
| `src/cim-ems/cim_ems/export.py` | source_package, _add_boundary, boundary_package, profiles, net, ... |
| `src/cim-ems/cim_ems/models/importer.py` | head, sniff, path, net, as_dict, ... |
| `src/cim-ems/cim_ems/models/store.py` | revision, db, package, db, db, ... |
| `src/cim-ems/cim_ems/mongo.py` | db, connect, ensure_indexes, runs_ttl_seconds, cfg |
| `src/cim-ems/cim_ems/publish.py` | snapshot_time, connection_name, connection_number, run_id, now, ... |
| `src/cim-ems/cim_ems/redundancy.py` | _aware, d |
| `src/cim-ems/cim_ems/results.py` | net, extract_loadflow, vl_id, net, flt, ... |
| `src/cim-ems/cim_ems/snapshot.py` | now, d, points, snap, _analogs, ... |
| `src/cim-ems/cim_ems/synthetic.py` | bindings, random_events, n, start_key, suffix, ... |
| `src/cim-ems/cim_ems/topology.py` | topology_hash, net |
| `src/cim-ems/tests/integration/test_conformity.py` | test_relicap_regions_validate_and_round_trip_exactly, test_smallgrid_node_breaker_validates, test_smallgrid_round_trip_with_boundary, region, test_smallgrid_switching_changes_topology_and_reconverges, ... |
| `src/cim-ems/tests/integration/test_cycle_estimation.py` | drop, conn, value, test_estimate_from_name_matched_bindings, test_user_list_with_unknown_element_and_double_outage, ... |
| `src/cim-ems/tests/integration/test_driver_e2e.py` | seed, test_driver_publishes_load_flow_and_follows_a_breaker, step, tmp_path, fn, ... |
| `src/cim-ems/tests/integration/test_estimation.py` | test_transfer_gate_on_cgmes_models, monkeypatch, test_gross_error_is_identified, load, test_voltage_only_is_not_observable, ... |
| `src/cim-ems/tests/integration/test_replay.py` | test_smallgrid_all_switches_match_uniquely, test_relicap_espheim_duplicate_names_are_ambiguous_not_guessed, test_replay_is_deterministic_and_matches_expected_open_count, test_relicap_svedala_prefix_names_are_resolved, _bindings, ... |
| `src/cim-ems/tests/unit/test_analog_proposal.py` | test_identical_labels_are_ambiguous_not_guessed, test_synthetic_tags_are_bound_exactly_or_left_ambiguous, test_voltage_sigma_scales_with_nominal_voltage, test_digital_and_unknown_quantity_tags_are_ignored, net, ... |
| `src/cim-ems/tests/unit/test_api.py` | db, test_save_refuses_own_points_and_bad_entries |
| `src/cim-ems/tests/unit/test_bindings_snapshot_topology.py` | net, test_proposal_reports_unmatched_and_ambiguous, test_exact_name_beats_tag_with_extra_suffix, net, test_tokens_split_letters_digits_and_keep_whole_words, ... |
| `src/cim-ems/tests/unit/test_cache.py` | test_naive_mongo_dates_become_utc |
| `src/cim-ems/tests/unit/test_contingency.py` | test_result_values_and_document_round_trip, net, run, test_overload_loading_percent, cs, ... |
| `src/cim-ems/tests/unit/test_demo.py` | test_simulator_executes_and_acks_breaker_command, setup, setup, setup, setup, ... |
| `src/cim-ems/tests/unit/test_diagrams.py` | tmp_path, test_names_shown_and_unbound_values_removed, test_switch_labels_closed_on_vs_off, test_generate_four_substations, tmp_path |
| `src/cim-ems/tests/unit/test_model_exchange.py` | test_config, tmp_path, package, package, test_round_trip_flags_lines_between_different_nominal_voltages, ... |
| `src/cim-ems/tests/unit/test_results_publish.py` | test_lf_parameters_from_connection_defaults, db, test_min_nominal_filter_and_switches_off, test_open_line_gives_not_calculated_values, test_ensure_points_creates_once_with_keys_in_connection_range, ... |
| `src/cim-ems/tests/unit/test_store_redundancy.py` | package, db, test_second_active_revision_rejected_by_index, package, db, ... |
| `src/cim-ems/tools/bindings_admin.py` | propose, main, package, tags, argv |
| `src/cim-ems/tools/build_demo.py` | package, substation_displays, known, _serialize, svg_dir, ... |
| `src/cim-ems/tools/fetch_test_models.py` | fetch_relicap, dest, main |
| `src/cim-ems/tools/gen_displays.py` | main, argv |
| `src/cim-ems/tools/import_model.py` | main |
| `src/cim-ems/tools/model_admin.py` | main |
| `src/cim-ems/tools/replay.py` | main, path, read_events |
| `src/inkscape-extension/scada.py` | effect, Get, effect, effect, effect, ... |
| `src/jscli/jscli/cli.py` | items, parser, add_output_options, value, args, ... |
| `src/jscli/jscli/formats.py` | fmt, json_cells, path, value, rows, ... |
| `src/jscli/jscli/http.py` | Response, Client, graphql, operation, path, ... |
| `src/jscli/jscli/shortcuts.py` | point, variables, value, update_variables, Operation, ... |

## Entry Points

- `src/cim-ems/cim_ems/bindings/catalog.py::element_catalog`

## Connected Communities

- **. +2 dirs · find** (24 cross-edges)
- **cim-ems/cim_ems +5 dirs** (21 cross-edges)
- **cim-ems/tools +3 dirs** (17 cross-edges)
- **cim-ems/cim_ems +2 dirs** (11 cross-edges)
- **. +2 dirs · test_change_stream_follows_upda…** (9 cross-edges)
- **cim-ems · tick** (8 cross-edges)
- **cim-ems · rv** (4 cross-edges)
- **cim-ems · to_state** (1 cross-edges)
- **cim_ems/bindings · score** (1 cross-edges)
- **. +1 dirs · limit_number** (1 cross-edges)
- **cim-ems/cim_ems · system_totals** (1 cross-edges)
- **cim_ems/bindings · candidate_tags** (1 cross-edges)
- **. +1 dirs · __init__ · . · http** (1 cross-edges)
- **. +1 dirs · write_seed** (1 cross-edges)
- **jscli/jscli · add_shortcuts** (1 cross-edges)
- **. +1 dirs · password** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-288")
explore(operation:"context", task:"understand . +10 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/cim-ems/cim_ems/bindings/catalog.py::element_catalog"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
