# Parity with the C64 Studio plugin

The F3 gate is parity with the `c64_asm` plugin of C64 Studio for Untitled 3000 (MIT, see `THIRD_PARTY_NOTICES.md`): its tests, ported, pass. This file lists every test function of `tests/c64_asm/*.py` and `tests/c64_asm/js/*.mjs` (a parametrized test is one row for all its cases) and the Go test that covers it.

Status:

- **ported**: covered by a Go test that existed before this audit.
- **ported now**: covered by a test added with this audit.
- **differs by design**: ported, but PageZero behaves differently on purpose; the reason is in the row.
- **not applicable**: Untitled 3000 glue, plugin manifest, web pane plumbing or a heuristic PageZero does not have; the reason is in the row.
- **missing**: not covered yet; the reason says what has to be built first. A row would say there what has to be built first; none is missing now.

Tests of real tools are opt-in: `PAGEZERO_VICE_TESTS=1` (VICE with `-sounddev dummy`, ROMs only from the local install), `PAGEZERO_REAL_TOOLS=1` (ACME, 64tass), petcat, cc65 and clangd are used when found. They skip when the tool is absent.

## Totals per file

| File | Tests | Ported | Ported now | Differs by design | Not applicable | Missing |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `test_assemblers.py` | 12 | 4 | 4 | 3 | 1 | 0 |
| `test_basic_plugin.py` | 29 | 17 | 0 | 3 | 9 | 0 |
| `test_basic.py` | 20 | 4 | 10 | 6 | 0 | 0 |
| `test_ca65.py` | 23 | 15 | 4 | 0 | 4 | 0 |
| `test_cc65.py` | 20 | 8 | 6 | 1 | 5 | 0 |
| `test_cgen.py` | 15 | 6 | 8 | 1 | 0 | 0 |
| `test_cheaders.py` | 7 | 0 | 7 | 0 | 0 | 0 |
| `test_cstep.py` | 13 | 0 | 13 | 0 | 0 | 0 |
| `test_csupport.py` | 24 | 12 | 7 | 0 | 5 | 0 |
| `test_cview.py` | 17 | 1 | 14 | 1 | 1 | 0 |
| `test_dbgfile.py` | 9 | 8 | 1 | 0 | 0 | 0 |
| `test_debug_parts.py` | 7 | 6 | 1 | 0 | 0 | 0 |
| `test_debug_pro.py` | 39 | 29 | 6 | 3 | 1 | 0 |
| `test_debugger.py` | 22 | 17 | 1 | 1 | 3 | 0 |
| `test_gfx_panes.py` | 10 | 7 | 1 | 1 | 1 | 0 |
| `test_gfx_web.py` | 3 | 1 | 0 | 0 | 2 | 0 |
| `test_gfx.py` | 18 | 17 | 0 | 0 | 1 | 0 |
| `test_manifest.py` | 3 | 0 | 0 | 0 | 3 | 0 |
| `test_opcodes_map.py` | 3 | 2 | 0 | 1 | 0 | 0 |
| `test_parse.py` | 6 | 0 | 4 | 2 | 0 | 0 |
| `test_plugin.py` | 25 | 15 | 4 | 0 | 6 | 0 |
| `test_real_basic.py` | 7 | 7 | 0 | 0 | 0 | 0 |
| `test_real_ca65.py` | 7 | 4 | 2 | 0 | 1 | 0 |
| `test_real_cc65.py` | 7 | 5 | 2 | 0 | 0 | 0 |
| `test_real_tools.py` | 3 | 0 | 3 | 0 | 0 | 0 |
| `test_real_vice_pro.py` | 5 | 5 | 0 | 0 | 0 | 0 |
| `test_real_vice.py` | 1 | 1 | 0 | 0 | 0 | 0 |
| `test_regex_speed.py` | 4 | 0 | 2 | 0 | 2 | 0 |
| `test_sbasic.py` | 22 | 21 | 0 | 1 | 0 | 0 |
| `js/test_gfx_logic.mjs` | 6 | 4 | 0 | 0 | 2 | 0 |
| **all** | **387** | **216** | **100** | **24** | **47** | **0** |

Applicable tests: 340; covered: 340 (340 of 340); missing: 0.


## `test_assemblers.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_detect (param)` | differs by design | `internal/toolchain/parity_test.go:TestParityDetect`. plugin falls back on an installed tool for plain code; PageZero builds it with zpasm (internal/build/build_test.go:TestBuildUndetectableUsesZPAsm) |
| `test_plans` | ported now | `internal/toolchain/parity_test.go:TestParityPlans` |
| `test_messages` | ported now | `internal/toolchain/parity_test.go:TestParityMessages` |
| `test_vice_argv` | differs by design | `internal/vice/session_test.go:TestArgs`. different, richer argv (-binarymonitor, model, warp options); no labels file on the command line (labels go through the binary monitor) |
| `test_a_project_output_dir_stays_in_the_source_folder (param)` | ported | `internal/project/project_test.go:TestCheckRelPath`. stricter: a/.. is refused too |
| `test_relative_output_dirs_inside (param)` | differs by design | `internal/project/project_test.go:TestCheckRelPath`. a/../out and . are refused (stricter), build/ and out/prg accepted |
| `test_a_symbolic_link_out_of_the_folder_is_refused` | ported | `internal/project/project_test.go:TestSymlinkEscape`, `internal/build/build_test.go:TestOutputSymlinkEscapeIsRefused` |
| `test_linked` | not applicable | the plugin's helper to find linked outputs; replaced by the symlink checks above |
| `test_find_program_searches_absolute_path_folders_only` | ported | `internal/settings/settings_test.go:TestResolve, TestResolveNeverCurrentDir` |
| `test_find_program_needs_the_executable_bit` | ported | `internal/settings/settings_test.go:TestResolve` |
| `test_find_program_on_windows` | ported now | `internal/settings/lookup_parity_test.go:TestIsScript`. .bat/.cmd refused (code fix in internal/settings/lookup.go); the drive/UNC cases run only on Windows (TestResolve) |
| `test_acme_names_the_symbol_list_itself` | ported now | `internal/toolchain/parity_test.go:TestParityMessages`, `parity_real_test.go:TestRealParityACMESymbolListDirective` |

## `test_basic_plugin.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_which_bas_files_are_c64_basic` | not applicable | Untitled 3000 plugin setting; PageZero decides by the project's language |
| `test_colours_and_problems` | ported | `internal/lang/basic/lexer_test.go:TestLexer`, `internal/lang/basic/lint_test.go:TestLintTargets`. the "there is no line 99" warning is basic.Lint |
| `test_hovers` | ported | `internal/langedit/langedit_test.go:TestParityHovers` |
| `test_structured_hovers_and_navigation` | ported | `internal/langedit/langedit_test.go:TestParityStructuredHoversAndNavigation` |
| `test_hex_addresses_in_structured_basic` | ported | `internal/langedit/langedit_test.go:TestParityHexAddressesInStructuredBasic` |
| `test_completion` | ported | `internal/langedit/langedit_test.go:TestParityBasicCompletion` |
| `test_definition_and_references` | ported | `internal/langedit/langedit_test.go:TestParityDefinitionAndReferences` |
| `test_definition_checks_a_stale_line_is_still_in_the_file` | ported | `internal/langedit/langedit_test.go:TestParityStaleLine` |
| `test_structured_references_before_the_first_analysis` | differs by design | analysis is synchronous and cached per buffer version (`TestAnalysisIsCachedAndFast`), so there is no "before the first analysis" |
| `test_a_very_long_caret_line_is_not_crunched` | ported | `internal/langedit/langedit_test.go:TestParityVeryLongCaretLine` |
| `test_renumber` | ported | `internal/lang/basic/renumber_test.go:TestRenumber`. the menu command is in internal/ui |
| `test_renumber_drops_a_result_for_an_edited_text` | not applicable | plugin worker threads; PageZero renumbers synchronously on the buffer |
| `test_a_huge_file_has_no_hover_definition_references_or_renumbering` | ported | `internal/langedit/langedit_test.go:TestParityHugeFile`. renumbering has its own cap in lang/basic |
| `test_line_lookup_does_not_read_the_view_line_by_line` | not applicable | Untitled 3000 view API |
| `test_is_basic_scans_a_bas_tab_once_per_change` | not applicable | Untitled 3000 view API |
| `test_build_writes_the_prg` | ported | `internal/build/builtin/builtin_test.go:TestBASICBuildsPRG` |
| `test_run_never_hands_vice_a_labels_file_from_the_folder` | not applicable | PageZero never passes a labels file to VICE (binary monitor) |
| `test_debug_never_hands_vice_a_labels_file_from_the_folder` | not applicable | same |
| `test_build_errors` | ported | `internal/build/builtin/builtin_test.go:TestBASICOrderAndDuplicateFail, TestSBASICMapsTokenizerErrors` |
| `test_petcat_comes_from_the_user_settings_only` | not applicable | PageZero does not run petcat; programs come from settings only (internal/build/build_test.go:TestResolveProgramsUsesSettingsOnly) |
| `test_open_a_prg_as_a_listing` | ported | `internal/lang/basic/detokenize_test.go:TestDetokenize`. opening in the UI: internal/ui |
| `test_generated_basic_pane` | differs by design | the generated listing of a .sbas file is the 6502 panel's `preview.SBasic` provider (`internal/preview/preview_test.go:TestSBasicListing`); there is no separate pane |
| `test_generated_basic_pane_of_a_huge_file` | differs by design | same; the panel caps its input |
| `test_debugging_on_basic_lines` | ported | `internal/debugger/session_test.go:TestBasicSupport`, `internal/ide/debug_test.go` |
| `test_a_basic_stop_keeps_hit_counts_cycles_and_changed_bytes` | ported | `internal/debugger/session_test.go:TestBasicSupport, TestIgnoreCountsLogpointsAndConditions` |
| `test_no_memory_read_after_the_program_went_on` | ported | `internal/debugger/session_test.go:TestBasicSupport` |
| `test_an_older_stops_variables_do_not_replace_a_newer_one` | not applicable | plugin pane message ordering; stops are immutable snapshots with sequence numbers (debugger.Stop.Seq) |
| `test_a_second_state_of_the_same_stop_wins` | not applicable | same |
| `test_a_basic_error_is_shown` | ported | `internal/debugger/session_test.go:TestBasicSupport` |

## `test_basic.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_a_program_is_linked_from_0801` | ported now | `internal/lang/basic/parity_test.go:TestParityProgramLinkedFrom0801` |
| `test_tokens (param)` | differs by design | `internal/lang/basic/parity_test.go:TestParityTokens, TestParityTokenControlCodes`. petcat reads REM {codes} and {300} differently from the plugin; PageZero follows petcat there. ?, pO and gO are as in the plugin and the ROM (a real VICE checks every abbreviation); {CBM-A}, {SHIFT-A} are not petcat names |
| `test_spaces_after_the_number_go_trailing_spaces_stay` | differs by design | `internal/lang/basic/parity_test.go:TestParitySpacesAfterTheNumber`. petcat keeps the blanks after the number |
| `test_control_code_errors` | differs by design | `internal/lang/basic/parity_test.go:TestParityControlCodeErrors`. no warning for a code outside a string; {300} wraps as in petcat |
| `test_pieces_for_the_colours` | ported | `internal/lang/basic/lexer_test.go:TestLexer` |
| `test_detokenize_round_trip` | differs by design | `internal/lang/basic/parity_test.go:TestParityDetokenizeRoundTrip`. petcat's listing is "   10 print"; the round trip of the program holds |
| `test_detokenize_refuses_other_files` | ported now | `internal/lang/basic/parity_test.go:TestParityDetokenizeRefusesOtherFiles` |
| `test_a_link_loop_is_cut_off` | ported now | `internal/lang/basic/parity_test.go:TestParityLinkLoopIsCutOff` |
| `test_line_number_checks` | differs by design | `internal/lang/basic/parity_test.go:TestParityLineNumberChecks`, `lint_test.go:TestLintTargets`. a bare line number is dropped as petcat does (no "empty" warning) |
| `test_length_checks` | ported now | `internal/lang/basic/parity_test.go:TestParityLengthChecks` |
| `test_same_variable_and_keywords_in_names` | ported now | `internal/lang/basic/lint_test.go:TestLintSameVariable, TestLintKeywordsInNames`. new basic.Lint |
| `test_capitals_are_no_keywords` | ported now | `internal/lang/basic/lint_test.go:TestLintCapitals`. new basic.Lint |
| `test_targets_of_every_form` | ported now | `internal/lang/basic/parity_test.go:TestParityTargetsOfEveryForm` |
| `test_renumber_every_target_form` | ported now | `internal/lang/basic/parity_test.go:TestParityRenumberEveryTargetForm` |
| `test_renumber_refuses` | ported now | `internal/lang/basic/parity_test.go:TestParityRenumberRefuses` |
| `test_long_input_is_linear` | ported now | `internal/lang/basic/parity_test.go:TestParityLongInputIsLinear`, `lint_test.go:TestLintLongInputIsLinear`. found two quadratic scans in the tokenizer; fixed |
| `test_mflpt (param)` | ported | `internal/c64/basicvars/basicvars_test.go:TestMFLPT` |
| `test_mflpt_known_bytes` | ported | `internal/c64/basicvars/basicvars_test.go:TestMFLPTKnownBytes, TestFormatFloat` |
| `test_decode_simple_variables_and_arrays` | differs by design | `internal/c64/basicvars/basicvars_test.go:TestSimpleVariablesAndArrays`. a function shows as "(function at $1234)" |
| `test_decode_stops_at_garbage` | ported | `internal/c64/basicvars/basicvars_test.go:TestBoundsAndGarbage` |

## `test_ca65.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_ca65_syntax (param)` | ported now | `internal/toolchain/parity_test.go:TestParityDetect`, `internal/toolchain/toolchain_test.go:TestDetect` |
| `test_the_entry_file_is_linked_first` | ported | `internal/toolchain/toolchain_test.go:TestCA65PlanLinksEntryFirstAndKeepsObjectsApart`. the project lists the sources; no folder scan |
| `test_a_cheap_local_label_alone_does_not_pick_ca65` | ported now | `internal/toolchain/parity_test.go:TestParityDetect`. the GNU .s classifier part: see test_which_s_files_are_6502 |
| `test_detect` | ported now | `internal/toolchain/parity_test.go:TestParityDetect` |
| `test_which_s_files_are_6502 (param)` | ported | `internal/toolchain/sfile_test.go:TestParitySFileIs6502` |
| `test_ca65_lines` | ported | `internal/lang/asm/parse_test.go:TestParityCA65Lines` |
| `test_zero_page_and_address_size` | ported | `internal/lang/asm/parse_test.go:TestParityZeroPageAndAddressSize` |
| `test_label_line (param)` | ported | `internal/lang/asm/parse_test.go:TestParityLabelLine` |
| `test_asm_plan` | ported | `internal/toolchain/toolchain_test.go:TestCA65PlanLinksEntryFirstAndKeepsObjectsApart`, `internal/build/build_test.go:TestBuildCA65`. PageZero uses the stock c64-asm.cfg |
| `test_c_files_and_too_many_sources` | not applicable | the project file lists sources; no folder scan |
| `test_a_ca65_file_is_decorated` | ported | `internal/lang/asm/parse_test.go:TestParityCA65Decorated`. the gutter shows cycles and size without an address (`InfoCell.NoAddr`) |
| `test_gnu_and_plain_s_files` | ported | `internal/langedit/langedit_test.go:TestParityGNUAndPlainSFiles` |
| `test_go_to_label_in_a_crlf_file (param)` | ported | `internal/langedit/langedit_test.go:TestParityGoToLabelInCRLFFile`, `internal/lang/asm/parse_test.go:TestParityLabelLineInCRLFText` |
| `test_hover_and_go_to_label` | ported | `internal/langedit/langedit_test.go:TestParityCA65HoverAndGoToLabel` |
| `test_build_a_pure_ca65_program` | ported | `internal/build/build_test.go:TestBuildCA65` |
| `test_a_ca65_error_becomes_a_diagnostic` | ported | `internal/toolchain/toolchain_test.go:TestGoldenParsers` |
| `test_a_s_file_of_a_c_program_builds_the_program` | ported | `internal/build/c_test.go:TestBuildCC65WithAsm` |
| `test_stepping_in_an_s_file_of_a_c_program` | ported now | `internal/ide/linestep_test.go:TestStepCommandsPickLineSteppingOnALine`. a C line steps by lines, an assembler line by instructions |
| `test_debugging_a_pure_ca65_build_reads_the_debug_file` | ported | `internal/build/debug_test.go`, `internal/debuginfo/formats_test.go:TestLd65Small` |
| `test_a_new_c_file_makes_the_folder_s_s_files_ca65` | not applicable | folder scan heuristics of the plugin |
| `test_is_asm_reads_the_tab_again_only_after_a_change` | not applicable | Untitled 3000 view API |
| `test_c_files_made_outside_the_editor_are_noticed` | not applicable | plugin folder cache |
| `test_ca65_builds_only_s_files` | ported | `internal/toolchain/compilers_test.go:TestClassifySource` |

## `test_cc65.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_find_suite_from_a_full_path` | ported | `internal/build/build_test.go:TestResolveCompilerPrograms` |
| `test_find_suite_from_path` | ported | `internal/settings/settings_test.go:TestResolve` |
| `test_find_suite_reports_what_is_missing` | ported | `internal/build/build_test.go:TestResolveCompilerPrograms`, `internal/toolchain/toolchain_test.go:TestPlans` |
| `test_find_suite_windows` | ported | `internal/settings/lookup.go (Windows only: .exe)`. runs only on Windows |
| `test_library_home` | ported now | `internal/toolchain/parity_test.go:TestParityCC65Home`. checks cfg/c64-asm.cfg rather than include/c64.h |
| `test_library_home_through_a_symbolic_link` | ported now | `internal/toolchain/parity_test.go:TestParityCC65Home` |
| `test_looks_like_cc65` | not applicable | no heuristic: the project names the compiler |
| `test_sources_of_a_folder` | not applicable | the project lists the sources |
| `test_a_loose_file_builds_alone` | not applicable | same |
| `test_too_many_sources` | not applicable | same |
| `test_plan` | differs by design | `internal/toolchain/compilers_test.go:TestCC65Plan`. generated assembly in build/<name>.gen, -I instead of --include-dir |
| `test_plan_optimisation` | ported now | `internal/toolchain/parity_test.go:TestParityCC65Optimisation`. no free-text option, so nothing to inject |
| `test_plan_with_the_users_own_linker_configuration` | not applicable | no user linker arguments in PageZero |
| `test_find_suite_refuses_without_a_library_folder` | ported now | `internal/toolchain/parity_test.go:TestParityCC65Home` |
| `test_parse_messages` | ported now | `internal/toolchain/parity_test.go:TestParityParseMessages` |
| `test_messages_on_generated_assembly_go_to_the_c_line` | ported | `internal/build/c_test.go:TestBuildCC65Errors` |
| `test_a_huge_generated_file_is_not_read` | ported | `internal/toolchain/compilers_test.go:TestCompilerPlansRefuseHostileInput` |
| `test_compile_flags` | ported now | `internal/lsp/flags_test.go:TestParityCompileFlags`. also the version number from `cc65 --version` |
| `test_the_starter_program_is_cc65_code` | ported | `internal/templates/templates_test.go:TestCAndProg8Templates` |
| `test_dbg_file_takes_raw_and_escaped_names` | ported | `internal/debuginfo/paths_test.go` |

## `test_cgen.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_rows_know_their_c_lines` | ported now | `internal/preview/parity_test.go:TestParityRowsKnowTheirCLines`. the rows are the disassembly of the linked program mapped by the ld65 debug file, not parsed from `cc65 -S` |
| `test_cycles_bytes_and_sums` | ported now | `internal/preview/parity_test.go:TestParityCyclesBytesAndSums`. sums per C line and per function (`Listing.Funcs`) |
| `test_runtime_routines` | ported now | `internal/preview/parity_test.go:TestParityRuntimeRoutineNames`, `internal/ui/preview_cview_test.go:TestParityPreviewRuntimeTooltip`, `internal/preview/real_test.go:TestRealCC65RuntimeRoutines` (opt-in, real cc65). a JSR or JMP into the runtime library carries the routine name (`Row.Runtime`, from the ld65 labels: not `_name`, not an `Lxxxx` label); the row tooltip gives cycles and bytes, the routine, what it does and that its own cycles are not counted |
| `test_runtime_help (param)` | ported now | `internal/preview/parity_test.go:TestParityRuntimeHelp` (all nine cases of the plugin and edge cases), `TestIsRuntimeName`. the table is Go data (`internal/preview/runtime.go`, attribution in `THIRD_PARTY_NOTICES.md`); the families (`incsp1` to `incsp8`, `booleq` ...) are matched by prefix and a list of suffixes, no regex. The descriptions are i18n messages (`rt_<name>` and `rt_fam_<prefix>` in en.toml and pl.toml, routine names untouched); `internal/ui/preview_cview_test.go:TestRuntimeDescriptionsInBothLanguages` checks that every routine has an English text equal to the Go table and a translated Polish one |
| `test_rows_are_capped` | ported now | `internal/preview/parity_test.go:TestParityRowsAreCapped`, `internal/preview/external_test.go:TestListingCapRows` |
| `test_same_file` | ported | `internal/debuginfo/paths_test.go:TestResolve`. file names are resolved to project paths by the debug-file resolver, not compared one by one |
| `test_same_file_takes_a_raw_windows_path` | ported | `internal/debuginfo/paths_test.go:TestResolve` (Windows drive-letter, escaped and UNC names), `internal/preview/external_test.go:TestPathsAreProjectRelativeOnWindows` |
| `test_c_lines_with_a_raw_windows_path` | ported | `internal/preview/external_test.go:TestPathsAreProjectRelativeOnWindows`, `internal/debuginfo/paths_test.go:TestResolve` |
| `test_a_labelled_long_branch_has_one_label_row` | ported now | `internal/preview/parity_test.go:TestParityLabelledLongBranchHasOneLabelRow` |
| `test_optimisation_and_command_line` | ported now | `internal/preview/parity_test.go:TestParityOptimisationAndCommandLine`, `internal/toolchain/parity_test.go:TestParityCC65Optimisation`. named levels (none, default, size, speed) instead of free `-O` words; anything else is dropped |
| `test_compile_reads_the_assembly` | differs by design | `internal/preview/parity_test.go:TestParityCompileWritesNothingToTheProject`, `internal/preview/external_test.go:TestCProviderCC65`. the compile reads the linked program and the debug file, not the assembly text; it runs in a private temporary folder. Kept on purpose: only the linked program has final addresses, bytes and the library's labels (the plugin's assembly has none of them, and shows cycles of text that the linker may still change), and the same path serves cc65, llvm-mos and oscar64, whose assembly differs in dialect |
| `test_compile_errors_name_the_file` | ported now | `internal/preview/parity_test.go:TestParityCompileErrorsNameTheFile`, `internal/preview/external_test.go:TestCProviderFailureMapsDiagnostics` |
| `test_compile_times_out` | ported | `internal/preview/external_test.go:TestCProviderTimeoutAndCancel` |
| `test_a_cancelled_compile_is_killed` | ported | `internal/preview/external_test.go:TestCProviderTimeoutAndCancel` |
| `test_a_huge_buffer_is_not_compiled` | ported | `internal/preview/external_test.go:TestCProviderTooLargeEntry` |

## `test_cheaders.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_prototypes_and_their_comments` | ported now | `internal/cheaders/cheaders_test.go:TestPrototypesAndTheirComments` |
| `test_macros_and_values` | ported now | `internal/cheaders/cheaders_test.go:TestMacrosAndValues` |
| `test_struct_layout` | ported now | `internal/cheaders/cheaders_test.go:TestStructLayout` |
| `test_completion_and_markdown` | ported now | `internal/cheaders/cheaders_test.go:TestCompletionAndMarkdown` |
| `test_build_reads_the_c64_headers_only` | ported now | `internal/cheaders/cheaders_test.go:TestBuildReadsTheC64HeadersOnly` |
| `test_the_real_headers` | ported now | `internal/cheaders/cheaders_test.go:TestTheRealHeaders`. opt-in: needs the cc65 headers |
| `test_array_counts_with_non_ascii_or_huge_digits` | ported now | `internal/cheaders/cheaders_test.go:TestArrayCountsWithNonASCIIOrHugeDigits` |

## `test_cstep.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_over_runs_a_call` | ported now | `internal/debugger/linestep_test.go:TestCStepOverRunsACall` |
| `test_into_follows_a_call_to_c_but_not_the_library` | ported now | `internal/debugger/linestep_test.go:TestCStepIntoFollowsACallToCButNotTheLibrary`, `TestStepLineIntoFollowsACallToAFunction` |
| `test_out_returns_to_the_caller` | ported now | `internal/debugger/linestep_test.go:TestCStepOutReturnsToTheCaller` |
| `test_a_breakpoint_on_the_way_stops_the_step` | ported now | `internal/debugger/linestep_test.go:TestCStepABreakpointOnTheWayStopsTheStep`, `TestStepLineABreakpointOnTheWayStops` |
| `test_a_one_line_loop_goes_round_once` | ported now | `internal/debugger/linestep_test.go:TestCStepAOneLineLoopGoesRoundOnce` |
| `test_the_first_step_from_a_breakpoint_may_stay_in_place` | ported now | `internal/debugger/linestep_test.go:TestCStepTheFirstStepFromABreakpointMayStayInPlace` |
| `test_a_call_that_does_not_return_means_running` | ported now | `internal/debugger/linestep_test.go:TestCStepACallThatDoesNotReturnMeansRunning`. the session does not wait for the subroutine: VICE's "next" runs on and the step ends at the next stop |
| `test_checkpoints_for_running_on` | ported now | `internal/debugger/linestep_test.go:TestCStepCheckpointsForRunningOn`, `TestLineTableSmallerRangeWinsAndLimits` |
| `test_c_step_is_quiet_until_it_stops` | ported now | `internal/debugger/linestep_test.go:TestStepLineIsQuietUntilItStops`. on the fake VICE: one resume, one stop, no events between |
| `test_c_step_holds_the_backend` | ported now | `internal/debugger/linestep_test.go:TestStepLineGoesOnAfterAPointIsEdited`. the step takes no lock: a point edited meanwhile halts the CPU through the session's hold, and the release goes on with the step (line-start checkpoints) |
| `test_c_step_lets_the_program_run` | ported now | `internal/debugger/linestep_test.go:TestStepLineLetsTheProgramRun`. temporary checkpoints on the line starts, deleted at the stop |
| `test_c_step_rejects_an_unknown_mode` | ported now | `internal/debugger/linestep_test.go:TestStepLineRejectsAnUnknownModeAndNeedsATable`, `TestCStepCheckpointsForRunningOn` |
| `test_state_reads_the_variables` | ported now | `internal/debugger/linestep_test.go:TestReadVariables`, `internal/ide/linestep_test.go:TestFetchCVars` |

## `test_csupport.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_a_c64_file_gets_the_keys` | not applicable | Untitled 3000 key contexts |
| `test_the_c_files_setting (param)` | not applicable | plugin setting |
| `test_a_folder_set_up_for_cc65_counts` | not applicable | folder heuristics |
| `test_a_parent_folder_set_up_for_cc65_counts` | not applicable | folder heuristics |
| `test_the_headers_are_read_again_after_a_failure` | ported now | `internal/ui/csupport_test.go:TestHeaderIndexIsReadOnceAndRetried` |
| `test_build_and_run_a_c_program` | ported | `internal/build/c_test.go:TestBuildCC65WithAsm`, `internal/ide/controller_test.go` |
| `test_c_build_errors_become_diagnostics` | ported | `internal/build/c_test.go:TestBuildCC65Errors` |
| `test_c_programs_come_from_the_user_settings` | ported | `internal/build/build_test.go:TestResolveProgramsUsesSettingsOnly` |
| `test_a_symbolic_link_c_output_is_not_written_through` | ported | `internal/build/build_test.go:TestOutputSymlinkEscapeIsRefused` |
| `test_a_bad_optimisation_setting` | ported | `internal/toolchain/compilers_test.go (ParseOptimize)` |
| `test_check_on_save` | ported now | `internal/build/check_test.go:TestParityCheckC`, `internal/ui/csupport_test.go:TestCheckMessagesBecomeUnderlinesAndProblems, TestRealCheckOnSave`. cc65 on the saved file into a temporary folder; one check per burst of saves |
| `test_no_check_when_switched_off` | ported now | `internal/ui/csupport_test.go:TestParityNoCheckWhenSwitchedOff`, `internal/settings/check_test.go:TestCheckOnSaveSetting`. `[lsp] check_on_save` |
| `test_a_project_cannot_turn_the_check_on` | not applicable | projects have no such setting (project files never name programs or switches of this kind) |
| `test_the_check_on_save_needs_a_trusted_folder (param)` | ported now | `internal/ui/csupport_test.go:TestParityTheCheckOnSaveNeedsATrustedFolder`. the check runs only in a trusted folder; a trust list that cannot be read (the plugin's editor without trust) trusts nothing; the reason is said once in the status line, with how to trust the folder |
| `test_the_check_on_save_without_cc65s_library_folder` | ported now | `internal/build/check_test.go:TestParityCheckCWithoutTheLibraryFolder`. said once in the status line |
| `test_no_c_build_without_cc65s_library_folder` | ported | `internal/build/c_test.go (needCC65 and the missing-tool diagnostics)`, `internal/toolchain/toolchain_test.go:TestPlans` |
| `test_every_output_is_checked_for_a_link` | ported | `internal/build/build_test.go:TestOutputSymlinkEscapeIsRefused` |
| `test_hover` | ported now | `internal/ui/csupport_test.go:TestParityHoverFromTheHeaderIndex, TestHoverPrefersClangdAndFallsBack`, `internal/cheaders/describe_test.go`. clangd first, the header index when it has nothing or is absent |
| `test_completion` | ported now | `internal/ui/csupport_test.go:TestParityCompletionFallsBackToTheIndex`, `internal/cheaders/describe_test.go`. no `waitr` snippet |
| `test_set_up_c_project` | ported | `internal/templates/templates_test.go:TestBuiltInTemplatesBuild` |
| `test_set_up_refuses_a_symbolic_link` | ported | `internal/templates/templates_test.go:TestCreateRefusesSymlinkAndBadParent` |
| `test_new_c_program` | ported | `internal/templates/templates_test.go:TestCAndProg8Templates` |
| `test_a_c_debug_session` | ported | `internal/ide/real_debug_c_test.go`, `internal/ide/c_breakpoints_test.go` |
| `test_a_missing_debug_file` | ported | `internal/build/c_test.go:TestBuildCC65ReleaseHasNoDebugFile` |

## `test_cview.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_the_provider_and_the_command` | ported now | `internal/ui/preview_parity_test.go:TestParityPreviewProviderForCAndHeader`. the command is View > Toggle 6502 Preview; a header gets "no preview" |
| `test_a_compile_fills_the_pane` | ported now | `internal/ui/preview_cview_test.go:TestParityPreviewCompileFillsThePane`, `internal/ui/preview_parity_test.go:TestParityPreviewRequestOptions`, `internal/ui/preview_c_test.go:TestPreviewCRunsOnDemandOnly`, `internal/preview/external_test.go:TestCProviderCC65`. the panel is native, so the checks are on its state and not on a web message: the request (compiler, level, header folders, the buffer's text), the status line names compiler, level and file (`cc65 speed`, the plugin's label), the caret line scrolls the rows (the plugin's `cursor`), the rows carry cost, line and routine, and the sums per line |
| `test_the_pane_s_optimisation` | ported now | `internal/ui/preview_cview_test.go:TestParityPreviewOptimisationChoice`. the header button `Opt: level…` (or View > 6502 Preview Optimisation…) opens the menu bar's popup with the levels (default, none, size, speed), the one in use checked and selected; arrows, Home, End, Enter and Escape work, and a click picks a row. The panel starts at the `optimize` of the target; the level goes into the request and only into the panel's build; a name that is not a level (`-O3; rm -rf /`, `-Oirs`) is refused. The plugin's free `-O` words are named levels here, as for the build |
| `test_a_tab_keeps_its_choice` | ported now | `internal/ui/preview_cview_test.go:TestParityPreviewTabKeepsItsChoice`. each tab keeps its own level (`openDoc.prevOpt`); a tab that was never given one follows its target |
| `test_a_stale_compile_is_dropped` | ported | `internal/preview/preview_test.go:TestServiceCancelsRunningBuild`, `TestServiceHideCancelsAndDropsOutcome` |
| `test_errors_show_in_the_pane` | ported now | `internal/ui/preview_parity_test.go:TestParityPreviewStatusShowsErrors` |
| `test_no_cc65` | ported now | `internal/ui/preview_parity_test.go:TestParityPreviewStatusShowsErrors`, `internal/preview/external_test.go:TestCProviderMissingTool` |
| `test_programs_come_from_the_user_settings` | ported now | `internal/ui/preview_parity_test.go:TestParityPreviewProgramsComeFromTheSettings`. an unknown compiler name in a project is refused when the project loads |
| `test_hover_and_click_go_to_the_c_line` | ported now | `internal/ui/preview_cview_test.go:TestParityPreviewHoverAndClickGoToTheCLine`, `internal/ui/preview_test.go:TestPreviewPanelShowsRowsAndSyncsLines`. pointing at a row lights its line in the editor (`view.Editor.Band`), the line is lit in every view of the document (the groups of a split) (`TestPreviewBandInEverySplitView`), and leaving the row, the panel or hiding the panel clears it in all of them; a click moves the caret to the line; the caret line scrolls and marks the rows |
| `test_the_key_needs_a_c64_c_file` | differs by design | `internal/ui/preview_parity_test.go:TestParityPreviewProviderForCAndHeader`. kept: the plugin has one command per language and limits the C key by a key context; View > Toggle 6502 Preview is one command for every language, so it cannot be tied to C files, and a header (or any file no provider handles) gets "no preview" where the plugin gives no key |
| `test_the_pane_compiles_only_in_a_trusted_folder` | ported now | `internal/ui/trust_test.go:TestPreviewCompilesLiveOnlyInATrustedFolder, TestTrustDialogExplainsAndCancelChangesNothing, TestSiblingFolderIsNotTrusted`, `internal/settings/trust_test.go`, `internal/preview/preview_test.go:TestServiceTrust`. the list of trusted folders is in the user settings (`[trust] folders`), set with File > Trust Project Folder (and the palette) after a confirmation; in a trusted folder C and Prog8 compile on edits (debounce) and on save, elsewhere only on Refresh, and the panel says the folder is not trusted |
| `test_trust_changed_is_followed_on_an_editor_with_trust` | ported now | `internal/ui/trust_test.go:TestTrustChangeBuildsOnlyAPanelOnScreen`. PageZero has no editor events: the trust commands call `trustChanged` themselves, and showing the panel reads the settings again, so the panel follows the list whatever its version |
| `test_no_compile_without_cc65s_library_folder` | ported now | `internal/preview/parity_test.go:TestParityNoCompileWithoutCC65Home` |
| `test_trust_changed_compiles_only_the_panes_on_screen` | ported now | `internal/ui/trust_test.go:TestTrustChangeBuildsOnlyAPanelOnScreen`, `internal/preview/preview_test.go:TestServiceTrustBuildsNothingWhileHidden, TestServiceLosingTrustStopsWaitingBuilds`. a hidden panel builds nothing when the trust changes and builds when shown; a visible one builds again |
| `test_a_hidden_pane_does_not_compile_on_save_or_typing` | ported now | `internal/preview/preview_test.go:TestServiceHiddenDoesNothing`, `internal/ui/preview_parity_test.go:TestParityPreviewEditsDoNotCompile` |
| `test_the_page_loading_does_not_compile_again` | not applicable | web page "ready" message of the plugin pane; the PageZero panel is native and has no page to load |
| `test_an_editor_without_trust_compiles_only_when_asked` | ported now | `internal/ui/trust_test.go:TestWithoutAReadableListTheCompilerRunsOnlyWhenAsked`. the equivalent of an editor without trust is a trust list that cannot be read: nothing is trusted, Refresh compiles, typing and saving do not |

## `test_dbgfile.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_lines_functions_and_variables` | ported | `internal/debuginfo/formats_test.go:TestLd65Small` |
| `test_source_map` | ported | `internal/debuginfo/formats_test.go:TestLd65Small` |
| `test_without_skip_the_generated_lines_count` | ported | `internal/debuginfo/formats_test.go:TestLd65WithoutSkipTheGeneratedLinesCount` |
| `test_a_huge_debug_file_is_refused` | ported | `internal/debuginfo/perf_test.go:TestLimitsAreWarnings, TestLimitsDropTheRest` |
| `test_inside` | ported | `internal/debuginfo/paths_test.go` |
| `test_garbage_is_skipped` | ported | `internal/debuginfo/formats_test.go:TestLd65GarbageIsSkipped` |
| `test_format_value` | ported now | `internal/debugger/linestep_test.go:TestFormatValue`. the words "signed" and "as a long" are translated in the pane (`FormatValueWords`) |
| `test_the_real_debug_file` | ported | `internal/debuginfo/real_test.go:TestLd65Real`. opt-in, needs cc65 |
| `test_ids_with_non_ascii_digits` | ported | `internal/debuginfo/formats_test.go:TestLd65IDsWithNonASCIIDigits` |

## `test_debug_parts.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_acme_report` | ported | `internal/debuginfo/formats_test.go:TestACMEReportPlugin` |
| `test_tass_listing` | ported | `internal/debuginfo/formats_test.go:TestTass64ListingPlugin` |
| `test_disassembler` | ported | `internal/m6502/disasm_test.go:TestDisassemblePluginSequence` |
| `test_protocol_encoding` | ported | `internal/vice/binmon/protocol_test.go:TestEncodeRequestGolden`, `commands_test.go:TestRegisters` |
| `test_client_against_a_stand_in_monitor` | ported | `internal/vice/binmon/client_test.go:TestPingResumeAndEvents` |
| `test_sprite_bytes_and_format` | ported | `internal/gfx/models_test.go:TestSpritePlugin` |
| `test_disk_image_command` | ported now | `internal/disk/disk_test.go:TestPETSCIINames, TestRoundTripSizes, TestListingAgainstC1541`. The plugin checks the c1541 command line; PageZero has no c1541 step, so the test checks the names, the image and (opt-in, `PAGEZERO_VICE_TESTS=1`) that c1541 lists and reads our image |

## `test_debug_pro.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_checkpoint_encoding` | ported now | `internal/vice/binmon/parity_test.go:TestParityRequestBytes` |
| `test_checkpoint_info` | ported | `internal/vice/binmon/commands_test.go:TestParseCheckpoint` |
| `test_banks` | ported | `internal/vice/binmon/commands_test.go:TestBanks`, `parity_test.go:TestParityBanksCutShort` |
| `test_short_register_answers` | ported now | `internal/vice/binmon/parity_test.go:TestParityShortRegisterAnswers` |
| `test_short_memory_answers` | differs by design | `internal/vice/binmon/parity_test.go:TestParityShortMemoryAnswers`. a reply with more bytes than said is malformed, not cut |
| `test_good_conditions (param)` | ported | `internal/vice/binmon/commands_test.go:TestValidateCondition` |
| `test_bad_conditions (param)` | ported | `internal/vice/binmon/commands_test.go:TestValidateCondition` |
| `test_memory_set_encoding` | ported now | `internal/vice/binmon/parity_test.go:TestParityRequestBytes`, `commands_test.go:TestMemoryGetSet` |
| `test_stopwatch_parsing` | ported | `internal/debugger/misc_test.go:TestParseStopwatch` |
| `test_stopwatch_over_a_socket` | ported | `internal/debugger/clock_test.go:TestClockReadSandwichedAndOneConnection` |
| `test_hits_and_ignored_hits` | ported | `internal/debugger/session_test.go:TestIgnoreCountsLogpointsAndConditions` |
| `test_conditions_vice_refuses` | ported | `internal/debugger/session_test.go:TestVICERefusesACondition` |
| `test_watchpoints_wait_for_the_program` | ported | `internal/debugger/session_test.go:TestAutostartWaitsForTheProgramToStart`. the controller now passes the start address (basic.SysAddress) |
| `test_a_breakpoint_on_the_start_address_stops (param)` | ported | `internal/debugger/session_test.go:TestAutostartWaitsForTheProgramToStart` |
| `test_a_breakpoint_stop_while_holding_is_told` | ported | `internal/debugger/session_test.go:TestBreakpointWhileRunningPausesOnlyForTheCommand` |
| `test_breakpoints_wait_for_a_c_step` | ported now | `internal/debugger/linestep_test.go:TestStepLineGoesOnAfterAPointIsEdited` |
| `test_changes_while_the_program_runs` | ported | `internal/debugger/session_test.go:TestBreakpointWhileRunningPausesOnlyForTheCommand` |
| `test_basic_line_breakpoints_count_hits` | ported | `internal/debugger/session_test.go:TestBasicSupport` |
| `test_no_basic_memory_read_while_the_program_runs` | ported | `internal/debugger/session_test.go:TestBasicSupport` |
| `test_a_new_connection_forgets_the_old_vices_checkpoints` | ported | `internal/debugger/session_test.go:TestExitAndRebind`, `real2_test.go:TestRealRebind` |
| `test_an_old_connections_closed_event_does_not_end_the_new_session` | ported | `internal/debugger/session_test.go:TestExitAndRebind` |
| `test_poke_checks` | ported | `internal/debugger/session_test.go:TestSetRegister`, `internal/vice/binmon/commands_test.go:TestMemoryGetSet` |
| `test_run_to_sets_its_own_temporary_checkpoint` | ported | `internal/debugger/session_test.go:TestRunToCursorDeletesItsCheckpoint` |
| `test_text_from_the_character_rom` | ported | `internal/c64/screen/screen_test.go:TestTextFromCharacterROM` |
| `test_a_charset_in_ram_of_another_bank` | ported | `internal/c64/screen/screen_test.go:TestCharsetInRAMOfAnotherBank` |
| `test_the_character_rom_inside_a_read` | ported | `internal/c64/screen/screen_test.go:TestCharacterROMShowsInBanks0And2Only` |
| `test_multicolour_and_extended_colour_text` | ported | `internal/c64/screen/screen_test.go:TestMulticolourAndExtendedColourText` |
| `test_bitmaps` | ported | `internal/c64/screen/screen_test.go:TestBitmaps` |
| `test_border_scroll_and_display_off` | ported | `internal/c64/screen/screen_test.go:TestBorderScrollAndDisplayOff` |
| `test_sprites` | ported | `internal/c64/screen/screen_test.go:TestSprites` |
| `test_render_is_quick` | ported | `internal/c64/screen/screen_test.go:TestRenderReusesTheImage` |
| `test_labels` | ported | `internal/debuginfo/formats_test.go:TestVICELabels` |
| `test_loose_lookups_use_an_index` | ported | `internal/debuginfo/debuginfo_test.go:TestSymbols`. PageZero looks names up in a map built once |
| `test_a_replaced_name_is_found` | not applicable | the plugin's mutable symbol dict; PageZero's Info is immutable |
| `test_expressions (param)` | differs by design | `internal/ide/parity_test.go:TestParityWatchExpressions`. label+N is a length, labels have no sizes; binary numbers are read (one resolver for every address prompt) |
| `test_bad_expressions (param)` | ported now | `internal/ide/parity_test.go:TestParityBadWatchExpressions` |
| `test_ops` | differs by design | `internal/ide/parity_test.go:TestParityWatchOps`. case is folded and repeats are accepted |
| `test_sys_address` | ported now | `internal/lang/basic/sys_test.go:TestSysAddress`. new basic.SysAddress; the controller passes it to Autostart (it passed nothing before) |
| `test_the_access_a_watchpoint_stopped_for` | ported | `internal/debugger/session_test.go:TestWatchpointAccess` |

## `test_debugger.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_breakpoints_are_marked` | ported | `internal/ide/breakpoints_test.go` |
| `test_the_plugin_needs_few_highlight_slots` | not applicable | Untitled 3000 highlight slots |
| `test_a_debug_session` | ported | `internal/ide/debug_test.go`, `internal/debugger/session_test.go` |
| `test_stops_before_the_program_starts_are_ignored` | ported | `internal/debugger/session_test.go:TestAttachDiscardsStartupEvents` |
| `test_kickassembler_cannot_debug` | differs by design | `internal/debuginfo/formats_test.go:TestKickDebugDump`. PageZero reads KickAssembler's debug dump (verified against KickAssembler 5.25) |
| `test_sprite_editor_round_trip` | ported | `internal/gfx/models_test.go:TestSpritePlugin`, `internal/ui/gfx_test.go` |
| `test_build_disk` | ported now | `internal/build/disk_test.go:TestBuildDisk`. The built-in writer builds the programs of a `.d64` target and writes the image; the status line is `status_build_disk` |
| `test_the_monitor_port` | ported | `internal/vice/session_test.go (freePort, TestLaunchAndStop)`. PageZero always takes a free port |
| `test_a_busy_monitor_port_is_reported` | not applicable | no configured monitor port |
| `test_a_huge_listing_is_refused` | ported | `internal/debuginfo/perf_test.go:TestHugeLinesAreSkipped` |
| `test_watchpoints_from_the_pane` | ported | `internal/ide/debug_test.go`, `internal/ui/debug_test.go` |
| `test_a_watchpoint_hit_and_the_pane` | ported | `internal/debugger/session_test.go:TestWatchpointAccess`, `internal/ui/debug_test.go` |
| `test_breakpoint_conditions` | ported | `internal/debugger/session_test.go:TestIgnoreCountsLogpointsAndConditions` |
| `test_the_add_watchpoint_command` | ported | `internal/ui/debug_test.go` |
| `test_the_screen_tab` | ported | `internal/ui/debug_test.go`, `internal/c64/screen` |
| `test_run_to_cursor_counts_cycles` | ported | `internal/ide/measure_test.go`, `internal/debugger/measure_test.go` |
| `test_cycle_counter_is_off_by_default (param)` | ported | `internal/debugger/clock_test.go:TestStopCyclesUnavailableMonitorCostsOneTimeout` |
| `test_cycle_counter_on_opens_the_text_monitor` | ported | `internal/vice/textmon_test.go`, `internal/vice/session_test.go:TestLaunchTextMonitor` |
| `test_a_project_cannot_open_the_text_monitor` | not applicable | project files never name programs or monitors |
| `test_run_to_cursor_without_the_counter` | ported | `internal/debugger/session_test.go:TestRunToCursorDeletesItsCheckpoint` |
| `test_caret_word` | ported | `internal/ui/measure_test.go:TestWordAt` |
| `test_changes_while_starting_wait` | ported | `internal/debugger/session_test.go:TestAutostartWaitsForTheProgramToStart` |

## `test_gfx_panes.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_edit_charset_at_caret_and_write_back` | ported | `internal/ui/gfx_test.go:TestEditInSourceCRLFRoundTrip`, `internal/gfx/source/rewrite_test.go` |
| `test_a_block_that_is_gone_becomes_a_new_one` | differs by design | `internal/ui/gfx_test.go:TestEditInSourceLosesLinkWhenBlockChanges`. the link is closed and the status says so; new blocks are inserted by source.NewBlock |
| `test_no_block_at_the_caret` | ported | `internal/ui/gfx_test.go:TestEditAtCaretNoData` |
| `test_screen_in_c` | ported | `internal/gfx/source/gfx_test.go:TestCArrays` |
| `test_rom_from_the_users_vice` | ported | `internal/ide/chargen_test.go` |
| `test_the_charset_editors_set_reaches_the_screen_editor` | not applicable | two web panes talking; native editors share one model |
| `test_insert_command_offers_the_choices` | ported | `internal/gfx/source/gfx_test.go:TestNewBlocks` |
| `test_an_unmarked_dotted_file_stays_dotted` | ported | `internal/gfx/source/gfx_test.go:TestAnUnmarkedDottedFileKeepsItsDirective` |
| `test_of_two_identical_blocks_the_one_read_is_written` | ported now | `internal/ui/gfx_parity_test.go:TestEditOfTwoIdenticalBlocksWritesTheOneOpened`. code fix: the link follows edits above the block |
| `test_rom_read_again_when_vice_changes_or_was_missing` | ported | `internal/ide/chargen_test.go:TestFindCharROMRefusesWrongSizeAndMissing` |

## `test_gfx_web.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_gfx_logic_under_node` | ported | `internal/gfx/tools_test.go:TestTransformsPorted, TestFloodAndBlocksPorted`, `see test_gfx_logic.mjs` |
| `test_every_page_script_parses` | not applicable | no web pages |
| `test_pages_set_text_only` | not applicable | no web pages |

## `test_gfx.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_charset_round_trip (param)` | ported | `internal/gfx/source/gfx_test.go:TestCharsetRoundTrip` |
| `test_screen_round_trip (param)` | ported | `internal/gfx/source/gfx_test.go:TestScreenRoundTrip` |
| `test_hand_written_acme_block_with_labels_and_comments` | ported | `internal/gfx/source/gfx_test.go:TestHandWrittenACMEBlockWithLabelsAndComments` |
| `test_runs_end_at_code_and_at_other_values` | ported | `internal/gfx/source/gfx_test.go:TestRunsEndAtCodeAndAtOtherValues` |
| `test_ca65_byt_and_kickassembler_comments` | ported | `internal/gfx/source/gfx_test.go:TestCA65BytAndKickAssemblerComments` |
| `test_an_unmarked_dotted_file_keeps_its_directive` | ported | `internal/gfx/source/gfx_test.go:TestAnUnmarkedDottedFileKeepsItsDirective` |
| `test_the_number_format_is_kept (param)` | ported | `internal/gfx/source/gfx_test.go:TestTheNumberFormatIsKept` |
| `test_the_values_a_line_are_kept` | ported | `internal/gfx/source/gfx_test.go:TestTheValuesALineAreKept` |
| `test_one_segment_screens` | ported | `internal/gfx/source/gfx_test.go:TestOneSegmentScreens` |
| `test_screen_comments_stay` | ported | `internal/gfx/source/gfx_test.go:TestScreenCommentsStay` |
| `test_c_arrays` | ported | `internal/gfx/source/gfx_test.go:TestCArrays` |
| `test_c_neighbouring_arrays` | ported | `internal/gfx/source/gfx_test.go:TestCNeighbouringArrays` |
| `test_unique_names_and_dialect_words` | ported | `internal/gfx/source/gfx_test.go:TestUniqueNamesAndDialectWords` |
| `test_numbers` | ported | `internal/gfx/source/gfx_test.go:TestNumbers` |
| `test_pathological_inputs_are_fast` | ported | `internal/gfx/source/speed_test.go:TestPathologicalInputsAreFast` |
| `test_rom_charset_from_a_vice_install` | ported | `internal/ide/chargen_test.go:TestFindCharROMUnixAndBundleLayouts` |
| `test_message_checks` | not applicable | web pane message checks |
| `test_the_installed_vices_rom` | ported | `internal/ide/real_gfx_test.go:TestRealGfxCharROMFromInstall`. opt-in |

## `test_manifest.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_editor_accepts_the_plugin_folder` | not applicable | Untitled 3000 plugin manifest |
| `test_docs_and_version` | not applicable | plugin manifest |
| `test_program_settings_are_machine_scoped` | not applicable | plugin manifest (PageZero: user settings only, internal/settings) |

## `test_opcodes_map.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_151_documented_opcodes_unique` | ported | `internal/m6502/opcodes_test.go:TestDocumentedOpcodes` |
| `test_well_known_entries` | ported | `internal/m6502/opcodes_test.go:TestWellKnownEntries` |
| `test_memory_map` | differs by design | `internal/c64/memmap/memmap_test.go:TestPluginCases`, `parity_test.go:TestParityMirror`. $D040 names its register; $F000 is described (KERNAL ROM) |

## `test_parse.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_constants_and_labels` | ported now | `internal/zpasm/plugin_parse_test.go:TestParityConstantsAndLabels` |
| `test_instructions (param)` | ported now | `internal/zpasm/plugin_parse_test.go:TestParityInstructions` |
| `test_tokens_for_colours` | differs by design | `internal/lang/asm/parity_test.go:TestParityTokensForColours`. punctuation is a token; * is an operator; BasicUpstart2 now a directive (lexer fix) |
| `test_value (param)` | ported now | `internal/zpasm/plugin_parse_test.go:TestParityValue` |
| `test_modes` | differs by design | `internal/zpasm/plugin_parse_test.go:TestParityModes`. a bare unknown word is a label |
| `test_long_runs_of_spaces_parse_in_linear_time` | ported now | `internal/zpasm/plugin_parse_test.go:TestParityLongRunsOfSpaces`, `internal/lang/asm/parity_test.go:TestParityLexerLongRunsOfSpaces` |

## `test_plugin.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_colours_cycles_and_context` | ported | `internal/lang/asm/parse_test.go:TestParityColoursAndCycles`. the tooltip text is translated (`lang_tip_cycles`) |
| `test_selection_sum` | ported | `internal/gutter/gutter_test.go:TestMacroCallShowsTotal`, `internal/preview/preview_test.go:TestSumString` |
| `test_settings_off` | not applicable | plugin settings |
| `test_hover` | ported | `internal/langedit/langedit_test.go:TestParityAsmHover` |
| `test_completion` | ported | `internal/langedit/langedit_test.go:TestParityAsmCompletion` |
| `test_build_and_run` | ported | `internal/build/build_test.go:TestBuildACMEAndDetection`, `internal/ide/controller_test.go` |
| `test_build_errors_become_diagnostics` | ported | `internal/build/build_test.go:TestBuildErrorsAndStaleOutput` |
| `test_no_assembler` | ported | `internal/build/build_test.go:TestBuildMissingTool` |
| `test_other_files_are_left_alone` | not applicable | plugin file-type filter |
| `test_a_changed_file_is_saved_before_the_build` | ported | `internal/ide/controller_test.go` |
| `test_wait_for_save` | not applicable | Untitled 3000 save callbacks |
| `test_programs_come_from_the_user_settings` | ported | `internal/build/build_test.go:TestResolveProgramsUsesSettingsOnly` |
| `test_a_project_value_equal_to_the_users_is_not_reported` | not applicable | plugin settings |
| `test_typing_is_debounced` | ported | `internal/gutter/gutter_test.go:TestServiceDebounceAndStale` |
| `test_a_big_file_is_not_parsed_while_typing` | ported | `internal/gutter/gutter_test.go:TestTooMuchSourceShowsNothing, TestWorkIsLinear` |
| `test_a_project_output_dir_cannot_leave_the_source_folder (param)` | ported | `internal/project/project_test.go:TestCheckRelPath` |
| `test_a_project_output_dir_falls_back_on_the_users` | not applicable | no user output dir |
| `test_a_symbolic_link_build_folder_is_refused` | ported | `internal/build/build_test.go:TestOutputSymlinkEscapeIsRefused` |
| `test_a_symbolic_link_output_file_is_not_written_through` | ported | `internal/build/build_test.go:TestOutputSymlinkEscapeIsRefused` |
| `test_a_symbolic_link_d64_is_not_written_through` | ported now | `internal/build/disk_test.go:TestBuildDiskSymlinkIsNotWrittenThrough`, plus `TestBuildDiskOutputFolderSymlinkEscapeIsRefused` and `TestBuildDiskDataFileSymlinkEscapeIsRefused` |
| `test_kickassembler_needs_a_trusted_folder (param)` | ported now | `internal/build/trust_test.go:TestParityKickAssemblerNeedsATrustedFolder` (named in the project or detected from the source, trusted or not), `internal/ui/trust_test.go:TestKickAssemblerBuildAsksToTrust`. an untrusted folder is not built (`build.ErrNeedsTrust`): the window asks, and "Trust and Build" trusts the folder and builds; a list that cannot be read trusts nothing |
| `test_acme_builds_in_an_untrusted_folder` | ported now | `internal/build/trust_test.go:TestParityACMEBuildsInAnUntrustedFolder`. ACME, 64tass and zpasm build in any folder; only KickAssembler runs code from the project |
| `test_a_symbol_list_symlink_is_not_written_through` | ported | `internal/build/build_test.go:TestOutputSymlinkEscapeIsRefused`, `internal/toolchain/parity_real_test.go:TestRealParityACMESymbolListDirective` |
| `test_the_build_passes_its_own_symbol_list_despite_the_source` | ported now | `internal/toolchain/parity_test.go:TestParityMessages`, `parity_real_test.go` |
| `test_a_project_monitor_port_is_ignored` | not applicable | no monitor port in project files |

## `test_real_basic.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_tokenizer_matches_petcat (param)` | ported | `internal/lang/basic/petcat_test.go:TestTokenizeMatchesPetcat`. opt-in with petcat |
| `test_listing_matches_petcat (param)` | ported | `internal/lang/basic/detokenize_petcat_test.go:TestDetokenizeMatchesPetcat`. opt-in |
| `test_structured_program_through_petcat` | ported | `internal/lang/sbasic/golden_test.go:TestPetcat`. opt-in |
| `test_border_colour_and_breakpoint_and_variables` | ported | `internal/debugger/real_test.go:TestRealBasic`. PAGEZERO_VICE_TESTS=1 |
| `test_ignored_hits_on_a_basic_line` | ported | `internal/debugger/real_test.go:TestRealConditionIgnoreAndLogpoint`. opt-in |
| `test_a_basic_error_stops_the_debugger` | ported | `internal/debugger/real2_test.go:TestRealBasic`. opt-in |
| `test_structured_program_runs` | ported | `internal/ide/real_test.go`. opt-in |

## `test_real_ca65.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_the_pane_compiles_the_buffer (param)` | ported now | `internal/preview/real_test.go:TestRealCC65PaneCompilesTheBuffer`. opt-in: PAGEZERO_PREVIEW_TOOLS=1, skips without cc65 |
| `test_the_pane_shows_cc65_errors` | ported now | `internal/preview/real_test.go:TestRealCC65PaneShowsErrors`. opt-in: PAGEZERO_PREVIEW_TOOLS=1, skips without cc65 |
| `test_build_a_pure_ca65_program` | ported | `internal/build/build_test.go:TestBuildCA65`. needs ca65 on PATH |
| `test_debug_a_pure_ca65_program` | ported | `internal/build/build_test.go:TestBuildDebugInfoCA65` |
| `test_a_breakpoint_in_the_s_file_of_a_c_program` | ported | `internal/ide/real_debug_c_test.go`. opt-in |
| `test_a_multi_file_program_starts_in_main_s (param)` | ported | `internal/toolchain/toolchain_test.go:TestCA65PlanLinksEntryFirstAndKeepsObjectsApart` |
| `test_without_main_s_the_edited_file_comes_first` | not applicable | the project names the entry source |

## `test_real_cc65.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_build` | ported | `internal/build/c_test.go:TestBuildCC65WithAsm`. needs cc65 |
| `test_a_projects_linker_files_are_not_used` | ported | `internal/toolchain/compilers_test.go:TestCC65Plan`. ld65 gets full paths from the install |
| `test_messages_land_on_c_lines` | ported | `internal/build/c_test.go:TestBuildCC65Errors` |
| `test_check_on_save` | ported now | `internal/build/check_test.go:TestParityRealCheckC`. needs cc65 |
| `test_library_folder_and_headers` | ported now | `internal/build/check_test.go:TestParityRealLibraryFolderAndHeaders`. needs cc65 |
| `test_clangd_accepts_the_set_up_files` | ported | `internal/lsp/clangd_test.go:TestRealClangd`. opt-in, needs clangd |
| `test_debug_a_c_program (param)` | ported | `internal/ide/real_debug_c_test.go`. opt-in |

## `test_real_tools.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_acme` | ported now | `internal/toolchain/parity_real_test.go:TestRealParityACME`. PAGEZERO_REAL_TOOLS=1 |
| `test_64tass` | ported now | `internal/toolchain/parity_real_test.go:TestRealParityTass64`. PAGEZERO_REAL_TOOLS=1 |
| `test_acme_symbol_list_directive_writes_nothing_outside` | ported now | `internal/toolchain/parity_real_test.go:TestRealParityACMESymbolListDirective`. PAGEZERO_REAL_TOOLS=1 |

## `test_real_vice_pro.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_a_write_watchpoint_on_the_border` | ported | `internal/debugger/real_test.go:TestRealBreakpointStepWatch`. PAGEZERO_VICE_TESTS=1 |
| `test_a_breakpoint_on_the_programs_start` | ported | `internal/debugger/real_test.go`. opt-in |
| `test_a_conditional_breakpoint_and_ignored_hits` | ported | `internal/debugger/real2_test.go:TestRealConditionIgnoreAndLogpoint`. opt-in |
| `test_memory_set_and_the_screen` | ported | `internal/debugger/real2_test.go:TestRealMemoryRegistersAndScreen`. opt-in |
| `test_cycles_between_stops` | ported | `internal/debugger/real_clock_test.go`. opt-in |

## `test_real_vice.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_breakpoint_step_and_memory` | ported | `internal/debugger/real_test.go:TestRealBreakpointStepWatch`. opt-in |

## `test_regex_speed.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_the_patterns_are_found` | not applicable | no regular expressions |
| `test_no_pattern_is_slow_on_pathological_text (param)` | ported now | `internal/noregexp/noregexp_test.go:TestNoRegexpInTheProgram`. replaced by a guard plus pathological tests of each scanner (toolchain, zpasm, gfx/source, debuginfo, basic) |
| `test_a_long_run_of_blank_lines_is_quick_to_classify` | ported now | `internal/toolchain/parity_test.go:TestParityBlankRunsAreNotCA65` |
| `test_the_rewritten_patterns_match_as_before` | not applicable | no regular expressions |

## `test_sbasic.py`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `test_labels_and_every_jump` | ported | `internal/lang/sbasic/sbasic_test.go:TestLabelsAndEveryJump` |
| `test_jumps_exact` | ported | `internal/lang/sbasic/sbasic_test.go:TestJumpsExact` |
| `test_label_problems` | differs by design | `internal/lang/sbasic/sbasic_test.go:TestProblemTable, TestDuplicateLabel`. RESTORE takes a label in PageZero (TestRestoreLabel) |
| `test_names` | ported | `internal/lang/sbasic/sbasic_test.go:TestNames` |
| `test_many_names_stay_unique` | ported | `internal/lang/sbasic/sbasic_test.go:TestManyNamesStayUnique` |
| `test_system_names_are_kept` | ported | `internal/lang/sbasic/sbasic_test.go:TestSystemNamesKept` |
| `test_constants_hex_and_binary` | ported | `internal/lang/sbasic/sbasic_test.go:TestConstantsHexAndBinary` |
| `test_comments_rem_and_continuation` | ported | `internal/lang/sbasic/sbasic_test.go:TestCommentsRemAndContinuation` |
| `test_data_is_kept_as_written` | ported | `internal/lang/sbasic/sbasic_test.go:TestDataIsKeptAsWritten` |
| `test_packing_rules` | ported | `internal/lang/sbasic/sbasic_test.go:TestPackingRules` |
| `test_packing_stays_within_80_characters` | ported | `internal/lang/sbasic/sbasic_test.go:TestPackingStaysWithin80Characters` |
| `test_start_and_step` | ported | `internal/lang/sbasic/sbasic_test.go:TestStartAndStep` |
| `test_too_many_lines` | ported | `internal/lang/sbasic/sbasic_test.go:TestTooManyLines` |
| `test_block_if_else` | ported | `internal/lang/sbasic/sbasic_test.go:TestBlockIfElse` |
| `test_no_jump_after_a_branch_that_leaves` | ported | `internal/lang/sbasic/sbasic_test.go:TestNoJumpAfterABranchThatLeaves` |
| `test_block_if_without_else` | ported | `internal/lang/sbasic/sbasic_test.go:TestBlockIfWithoutElse` |
| `test_loops` | ported | `internal/lang/sbasic/sbasic_test.go:TestLoops` |
| `test_loop_problems` | ported | `internal/lang/sbasic/sbasic_test.go:TestProblemTable` |
| `test_source_map` | ported | `internal/lang/sbasic/sbasic_test.go:TestSourceMap` |
| `test_problems_of_the_listing_map_back` | ported | `internal/build/builtin/builtin_test.go:TestSBASICMapsTokenizerErrors`, `internal/lang/sbasic/sbasic_test.go:TestLongLines` |
| `test_used_before_assigned` | ported | `internal/lang/sbasic/sbasic_test.go:TestUsedBeforeAssigned` |
| `test_pieces` | ported | `internal/lang/sbasic/lexer_test.go:TestLexer` |

## `js/test_gfx_logic.mjs`

| Plugin test | Status | PageZero test / reason |
| --- | --- | --- |
| `pixels: hires bits and multicolor bit pairs` | ported | `internal/gfx/models_test.go:TestCharsetPixels, TestHiresConflict` |
| `transforms: invert, flips, rotate, roll` | ported | `internal/gfx/tools_test.go:TestTransformsPorted` |
| `screen codes of typed characters` | ported | `internal/gfx/models_test.go:TestScreenCode` |
| `fill, line, rectangle, blocks` | ported | `internal/gfx/tools_test.go:TestFloodAndBlocksPorted` |
| `checking lists from the plugin` | not applicable | JS page message checks |
| `saved state: every field is checked, a bad one gets its default` | not applicable | JS page state |
