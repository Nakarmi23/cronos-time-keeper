# Changelog

## [0.4.0](https://github.com/Nakarmi23/cronos-time-keeper/compare/v0.3.0...v0.4.0) (2026-12-23)


### Features

* **build:** say so in the header and --version on Development builds ([04a5798](https://github.com/Nakarmi23/cronos-time-keeper/commit/04a5798b9ae5c66d5d268182fc576a1c3c704ca2))
* **cli:** install the newest release with cronos update ([2630a6d](https://github.com/Nakarmi23/cronos-time-keeper/commit/2630a6daa6482373fe79dc8dfcd0aa279412693b)), refs [#164](https://github.com/Nakarmi23/cronos-time-keeper/issues/164)
* **cli:** save the Release Notes after cronos update ([6b3782c](https://github.com/Nakarmi23/cronos-time-keeper/commit/6b3782c695aab20f56f55c8202d65b3ee45770be))
* **cli:** show whether an Update is available with cronos update --check ([226fafb](https://github.com/Nakarmi23/cronos-time-keeper/commit/226fafb7f0d38cb1ffbb6baece727ab84efa0589)), refs [#168](https://github.com/Nakarmi23/cronos-time-keeper/issues/168)
* **install:** update an existing Cronos on Windows with update.ps1 ([35a22e0](https://github.com/Nakarmi23/cronos-time-keeper/commit/35a22e046f2ad5d56de9cf4b1eb7e3ed9886cbae)), refs [#171](https://github.com/Nakarmi23/cronos-time-keeper/issues/171)
* **install:** update an existing Cronos with update.sh ([#179](https://github.com/Nakarmi23/cronos-time-keeper/issues/179)) ([24f344d](https://github.com/Nakarmi23/cronos-time-keeper/commit/24f344d72b0eea27c611b825ab26affcee9958f0)), refs [#170](https://github.com/Nakarmi23/cronos-time-keeper/issues/170)
* **paths:** keep Development builds' config and database apart ([81d023f](https://github.com/Nakarmi23/cronos-time-keeper/commit/81d023f8fe3048f34b8e60c6ee11862ff56d252c)), refs [#189](https://github.com/Nakarmi23/cronos-time-keeper/issues/189)
* **service:** keep the last version opened and saved Release Notes ([9751995](https://github.com/Nakarmi23/cronos-time-keeper/commit/9751995e810b4f514d013f396cef27b6b3799fc2))
* **service:** keep Update state in the database ([b0f5e0d](https://github.com/Nakarmi23/cronos-time-keeper/commit/b0f5e0ddfb6101d99febf71c0f0eb9b5f6221f43))
* **ui:** offer an Update when the TUI opens ([9073918](https://github.com/Nakarmi23/cronos-time-keeper/commit/90739180cbc5f866f9856348bdde8d237d02e3fb)), refs [#165](https://github.com/Nakarmi23/cronos-time-keeper/issues/165)
* **ui:** scroll the Release Notes with the mouse wheel ([e7c736b](https://github.com/Nakarmi23/cronos-time-keeper/commit/e7c736b6f82a614692fd54ddf7e403967e9fac21)), refs [#184](https://github.com/Nakarmi23/cronos-time-keeper/issues/184)
* **ui:** show Release Notes after a version change ([3042291](https://github.com/Nakarmi23/cronos-time-keeper/commit/3042291c800a026f169b2efc75017f379ab56e39))
* **ui:** show Update progress, allow cancelling, and relaunch ([ab9f52a](https://github.com/Nakarmi23/cronos-time-keeper/commit/ab9f52adc5e2d51cd0acf20e4544d8c9602add0d)), refs [#166](https://github.com/Nakarmi23/cronos-time-keeper/issues/166)
* **update:** give Development builds no Updater ([76a8176](https://github.com/Nakarmi23/cronos-time-keeper/commit/76a8176579ea7b4ee5bed92a8eb6c0f45ab52e12))
* **update:** skip the TUI check and refuse cronos update in Development builds ([fc5505d](https://github.com/Nakarmi23/cronos-time-keeper/commit/fc5505d35115697a1244a0f9ad08a22cbc70b08c))


### Bug Fixes

* **install:** leave the user PATH alone when the folder is on the system PATH ([976dea0](https://github.com/Nakarmi23/cronos-time-keeper/commit/976dea020678414c7a8aebdbcbda251003023cf0))
* **install:** replace a running cronos.exe on Windows ([3b7b2b4](https://github.com/Nakarmi23/cronos-time-keeper/commit/3b7b2b49249e6ff1988b1058badd52476fbd5940))
* **install:** surface a failed restore and test install while .old is locked ([b7599a7](https://github.com/Nakarmi23/cronos-time-keeper/commit/b7599a753559b7dc5c44b376b9af9716a2c1cb51))
* **service:** suggest cronos update when the database is newer than the build ([76831c1](https://github.com/Nakarmi23/cronos-time-keeper/commit/76831c1fc23041613d9361b0cb2e6adb88d14c2b))
* **update:** point Development builds at the releases page only ([b8ab475](https://github.com/Nakarmi23/cronos-time-keeper/commit/b8ab475128fbd8ad37ec7eac371adf7c134826c1))


### Build and Dependencies

* **deps:** bump the go-modules group with 2 updates ([c5efef1](https://github.com/Nakarmi23/cronos-time-keeper/commit/c5efef191b98166dfca880466a0fb90dc6a86cc8))
* **deps:** bump the go-modules group with 3 updates ([16d7e7c](https://github.com/Nakarmi23/cronos-time-keeper/commit/16d7e7ce7b202b160fd6f1c04a892fc5b2f33a45))
* **go:** require Go 1.26.12 for standard library security fixes ([3013faa](https://github.com/Nakarmi23/cronos-time-keeper/commit/3013faa5a5921836120c7e0329c6b5c129a2ad58))
* **release:** mark release archive names as a contract with installed copies ([3373b3c](https://github.com/Nakarmi23/cronos-time-keeper/commit/3373b3c5129ccacc7c40fc4e3fa6ca21fb57191f))

## [0.3.0](https://github.com/Nakarmi23/cronos-time-keeper/compare/v0.2.1...v0.3.0) (2026-12-06)


### Features

* **ui:** separate the start and continue keys in Entries ([60b2216](https://github.com/Nakarmi23/cronos-time-keeper/commit/60b2216753f5d079645efa24e5338b7853385762))
* **ui:** start the TUI on the Entries pane ([ff6be74](https://github.com/Nakarmi23/cronos-time-keeper/commit/ff6be74d4e4153f2cb78c23c3a01067e50426452))

## [0.2.1](https://github.com/Nakarmi23/cronos-time-keeper/compare/v0.2.0...v0.2.1) (2026-12-06)


### Build and Dependencies

* **deps:** bump charm.land/bubbletea/v2 ([9bbfa5e](https://github.com/Nakarmi23/cronos-time-keeper/commit/9bbfa5e3afb349ffaa2ff67d435a735b516c8b62))

## [0.2.0](https://github.com/Nakarmi23/cronos-time-keeper/compare/v0.1.0...v0.2.0) (2026-12-05)


### Features

* add install scripts for macOS, Linux and Windows ([0501d66](https://github.com/Nakarmi23/cronos-time-keeper/commit/0501d661c88cf98779411b755e6de3f8a0fc5fb0))

## 0.1.0 (2026-12-05)


### ⚠ BREAKING CHANGES

* StartTimer fails with ErrNoDescription when switching from a Timer with no Description and no EndedDescription.
* **cli:** in scripts, cronos start fails when it would switch from a Timer with no Description, unless --stop-description is given.
* cronos stop fails for a Timer with no Description unless -d is given.

### Features

* accept am/pm in typed times ([c4c96c1](https://github.com/Nakarmi23/cronos-time-keeper/commit/c4c96c1e40f5187a5d79d522cf028cb7c043b990)), closes [#113](https://github.com/Nakarmi23/cronos-time-keeper/issues/113)
* add time_format setting and show 12h in the CLI ([c51a751](https://github.com/Nakarmi23/cronos-time-keeper/commit/c51a7512358bbdd6049b5c60cd946a97d887cfdc)), closes [#114](https://github.com/Nakarmi23/cronos-time-keeper/issues/114)
* **cli:** add --version flag ([7e52bb4](https://github.com/Nakarmi23/cronos-time-keeper/commit/7e52bb4471521b93e263de93da3e8cc606ce5ed2))
* **cli:** add `client add`, `client list` and `client show` ([b0967b8](https://github.com/Nakarmi23/cronos-time-keeper/commit/b0967b80e9e85c7f4536827241cfad2b90c3fce6))
* **cli:** add `project add`, `project list` and `project show` ([f8fb2da](https://github.com/Nakarmi23/cronos-time-keeper/commit/f8fb2dac94aba55f45b72514ea450f727d14d76c))
* **cli:** add `project edit` to change and move Projects ([b4a5dbe](https://github.com/Nakarmi23/cronos-time-keeper/commit/b4a5dbe47816623424736d62e6bda61f9e9431c5))
* **cli:** add archive and restore for Clients and Projects ([5dfe891](https://github.com/Nakarmi23/cronos-time-keeper/commit/5dfe8917d3cf7ea6761241142e6e1ca87c7f056c))
* **cli:** add cobra root command over the domain service ([397572c](https://github.com/Nakarmi23/cronos-time-keeper/commit/397572c06871bb9335a81546dc24d553773ea93a))
* **cli:** add delete for Clients and Projects ([bd24c09](https://github.com/Nakarmi23/cronos-time-keeper/commit/bd24c098bacbab9e1d1cf838ffc145b75a6d012f))
* **cli:** ask for the running Timer's Description before switching ([355d679](https://github.com/Nakarmi23/cronos-time-keeper/commit/355d679f117a8dc2d309401ac890ed1f35899719))
* **cli:** default `client add` currency from the config ([b5b895d](https://github.com/Nakarmi23/cronos-time-keeper/commit/b5b895d8a6ee9023faabb9a4ff46c320ee0f8c77))
* **client:** add `client edit` to change a Client's details ([67e1374](https://github.com/Nakarmi23/cronos-time-keeper/commit/67e1374d1616d285050b5bb8aeb62792c4872f47)), closes [#5](https://github.com/Nakarmi23/cronos-time-keeper/issues/5)
* **cli:** manage Entries with cronos entry add, list, show, edit and delete ([53c72de](https://github.com/Nakarmi23/cronos-time-keeper/commit/53c72defda18443656ff7a72504be7d603d6a9b7)), closes [#86](https://github.com/Nakarmi23/cronos-time-keeper/issues/86)
* **cli:** show a Client's creation time in its JSON ([36c2a85](https://github.com/Nakarmi23/cronos-time-keeper/commit/36c2a8513fd9d4df2cf2f13bb64dc891533784b7)), closes [#95](https://github.com/Nakarmi23/cronos-time-keeper/issues/95)
* **cli:** start, stop and show the Timer with cronos start, stop and status ([b51f28c](https://github.com/Nakarmi23/cronos-time-keeper/commit/b51f28c2c3955adeb37155f0f2f59b34add808da)), closes [#85](https://github.com/Nakarmi23/cronos-time-keeper/issues/85)
* **config:** add config file with `config get` and `config set` ([f3270c5](https://github.com/Nakarmi23/cronos-time-keeper/commit/f3270c582da4739992b6b77e6187f327e70f251e))
* **config:** default default_currency to USD ([709a14e](https://github.com/Nakarmi23/cronos-time-keeper/commit/709a14ea4350454566f5521ba2db9506d7db6c70))
* **config:** drop the theme key ([6a4ce66](https://github.com/Nakarmi23/cronos-time-keeper/commit/6a4ce661cf1342234de43644e310625e431cf611))
* **config:** write date_format and week_start defaults on startup ([56d81d1](https://github.com/Nakarmi23/cronos-time-keeper/commit/56d81d1eafbdfd02c7d0e681f62e20f7e6325804))
* find the config file and database where each platform expects them ([a8b076b](https://github.com/Nakarmi23/cronos-time-keeper/commit/a8b076b0a2b14f2cdfd8276a459f8974ed5bd715)), closes [#139](https://github.com/Nakarmi23/cronos-time-keeper/issues/139)
* require a Description to end a Timer by switching too ([fdcb50f](https://github.com/Nakarmi23/cronos-time-keeper/commit/fdcb50fcce18141fb45342fdaf7d48466cffd765))
* require a Description to stop the Timer ([f4813a3](https://github.com/Nakarmi23/cronos-time-keeper/commit/f4813a31dccd5b0079f5b7d6a0255a467f21bfd1))
* **service:** add, edit, delete and list Entries ([f7b735d](https://github.com/Nakarmi23/cronos-time-keeper/commit/f7b735d81f27cae323542995d75067b5e9b06e7e)), closes [#86](https://github.com/Nakarmi23/cronos-time-keeper/issues/86)
* **service:** add, list and resolve Clients ([6b74281](https://github.com/Nakarmi23/cronos-time-keeper/commit/6b7428189f19247d7774aa2a6131501d55324367))
* **service:** add, list and resolve Projects ([5d4a677](https://github.com/Nakarmi23/cronos-time-keeper/commit/5d4a6771a1e25caa021aa1b874e48913b655ebda))
* **service:** archive and restore Clients and Projects ([d48be07](https://github.com/Nakarmi23/cronos-time-keeper/commit/d48be07e4c36f63ef8c16a0ed0458ffe69964a6b))
* **service:** check an Entry before saving it, and warn when a move changes its Rate ([defbd0e](https://github.com/Nakarmi23/cronos-time-keeper/commit/defbd0e0022c158222dd8dbbf7597a7cde30b436))
* **service:** check an update's warnings and errors without making it ([a7ae3a2](https://github.com/Nakarmi23/cronos-time-keeper/commit/a7ae3a2b3335d76c5edbf58b255000a7c8da3988)), closes [#28](https://github.com/Nakarmi23/cronos-time-keeper/issues/28)
* **service:** count each Client's and Project's time this Week ([58abc93](https://github.com/Nakarmi23/cronos-time-keeper/commit/58abc9340ce7984361b180a0cdbc9c66aac0edec))
* **service:** delete Clients and Projects ([0d29cc4](https://github.com/Nakarmi23/cronos-time-keeper/commit/0d29cc4f3a8dbd10434035f625d539dd9564ad9e))
* **service:** edit and move Projects ([b14ac4e](https://github.com/Nakarmi23/cronos-time-keeper/commit/b14ac4e70eb2e215cf20329f1b784c4985d333ad))
* **service:** open SQLite database and run versioned migrations ([502dbde](https://github.com/Nakarmi23/cronos-time-keeper/commit/502dbde61b67edd3ad40a4204e46845c26f933bf))
* **service:** preview a few of a Client's Projects with their counts ([c878bfb](https://github.com/Nakarmi23/cronos-time-keeper/commit/c878bfb1967b523c1f1fe204d47618b78b946a5c))
* **service:** report whether the data changed since last asked ([76a851b](https://github.com/Nakarmi23/cronos-time-keeper/commit/76a851b2ba7c2813f96076674a1af42f1a627047)), closes [#33](https://github.com/Nakarmi23/cronos-time-keeper/issues/33)
* **service:** suggest the Slug a new Client's name would get ([f04a33e](https://github.com/Nakarmi23/cronos-time-keeper/commit/f04a33e596fe766f7e513855ee45684209242115))
* **service:** suggest the Slug a new Project's name would get ([2b9bb65](https://github.com/Nakarmi23/cronos-time-keeper/commit/2b9bb65eb7ba26108986c901e9a40e9f22f27e69))
* **service:** track time as Entries with a single running Timer ([8fbb3fd](https://github.com/Nakarmi23/cronos-time-keeper/commit/8fbb3fd84327ff6f10c00d673fd71c2df10c60a7)), closes [#85](https://github.com/Nakarmi23/cronos-time-keeper/issues/85)
* **ui:** add a command line with :q and :set ([ec3529c](https://github.com/Nakarmi23/cronos-time-keeper/commit/ec3529c3e4748f2795e045adad9aedb8066ad408))
* **ui:** add a Projects tab with archive, restore and delete ([192e3b1](https://github.com/Nakarmi23/cronos-time-keeper/commit/192e3b15b467e2144eeca1c638e9032b39bc1a1c))
* **ui:** add a tab bar and a Clients tab ([0f2e9ed](https://github.com/Nakarmi23/cronos-time-keeper/commit/0f2e9ed679896fb5759f7428664396ed9b167706))
* **ui:** add and edit Projects from the Projects tab ([4877971](https://github.com/Nakarmi23/cronos-time-keeper/commit/48779718437a55713102934adf69fa3534c8b74c))
* **ui:** add the Messages pane in the full tier ([e14ae19](https://github.com/Nakarmi23/cronos-time-keeper/commit/e14ae190602529d61af90de5672fc88b2e6ef357)), closes [#69](https://github.com/Nakarmi23/cronos-time-keeper/issues/69)
* **ui:** add, edit and delete Entries in the TUI ([aef1a7e](https://github.com/Nakarmi23/cronos-time-keeper/commit/aef1a7e3a222da11d97a21e8619392f5af276652)), closes [#91](https://github.com/Nakarmi23/cronos-time-keeper/issues/91)
* **ui:** ask before continuing an Entry ([bb159aa](https://github.com/Nakarmi23/cronos-time-keeper/commit/bb159aa1a49f48734b1b627ab61748308616eb54))
* **ui:** ask before saving an edit that brings warnings ([83165da](https://github.com/Nakarmi23/cronos-time-keeper/commit/83165da89108bf29dca5010f5d66ec6740a71f65)), closes [#28](https://github.com/Nakarmi23/cronos-time-keeper/issues/28)
* **ui:** clear all narrowing with a global X ([9760c1a](https://github.com/Nakarmi23/cronos-time-keeper/commit/9760c1aaeb42f8d44b0cd464abe2a177a305f01a)), closes [#110](https://github.com/Nakarmi23/cronos-time-keeper/issues/110)
* **ui:** clear narrowing left to right, and widen Entries a level at a time ([bab16c0](https://github.com/Nakarmi23/cronos-time-keeper/commit/bab16c0e8e508df97726e8e4380e88f6e046efe3))
* **ui:** click to focus panes and rows, wheel to scroll lists ([c1acdf6](https://github.com/Nakarmi23/cronos-time-keeper/commit/c1acdf6e2aaf078410480567231821fca4b22f78)), closes [#32](https://github.com/Nakarmi23/cronos-time-keeper/issues/32)
* **ui:** collapse the Messages pane in the accordion tier ([5213fc6](https://github.com/Nakarmi23/cronos-time-keeper/commit/5213fc637ced08adf1ae2b2fcc5d40425044cef4)), closes [#70](https://github.com/Nakarmi23/cronos-time-keeper/issues/70)
* **ui:** confirm deletes in a reusable dialog over the screen ([28b31d9](https://github.com/Nakarmi23/cronos-time-keeper/commit/28b31d95ac5b887d52b965e8f5b5c12236dd0e7f))
* **ui:** continue an Entry with s ([ad19fc4](https://github.com/Nakarmi23/cronos-time-keeper/commit/ad19fc49cfc18b82ee7060e38794b4756d0feb24)), closes [#90](https://github.com/Nakarmi23/cronos-time-keeper/issues/90)
* **ui:** describe the focused Client or Project in Detail ([29228af](https://github.com/Nakarmi23/cronos-time-keeper/commit/29228af4a977a9c8845ad5527a7b590112df24af)), closes [#26](https://github.com/Nakarmi23/cronos-time-keeper/issues/26)
* **ui:** dim the cursor in panes without focus ([3826f51](https://github.com/Nakarmi23/cronos-time-keeper/commit/3826f510ec23ec0a6f3fbf0a774ec44cdcac5a90)), closes [#118](https://github.com/Nakarmi23/cronos-time-keeper/issues/118)
* **ui:** fade the hint bar's strip from the terminal background ([af950ea](https://github.com/Nakarmi23/cronos-time-keeper/commit/af950eab5cac84db6ef171a8671dcdc9c0e2990c))
* **ui:** fill unfocused popup buttons faintly so they read as buttons ([80f2b7d](https://github.com/Nakarmi23/cronos-time-keeper/commit/80f2b7d4322fdfd6986bd81526eb60bfb3a141ca))
* **ui:** filter Projects by Client and open them from the Clients tab ([c8e6a7f](https://github.com/Nakarmi23/cronos-time-keeper/commit/c8e6a7f88637c7b69debebb52d17dfe38f9bdb4d))
* **ui:** fit the Track layout to narrow and small terminals ([cd2cb2b](https://github.com/Nakarmi23/cronos-time-keeper/commit/cd2cb2ba35359c4135a5d09b06430f97c4788a51)), closes [#31](https://github.com/Nakarmi23/cronos-time-keeper/issues/31)
* **ui:** give the confirmation dialog Cancel and action buttons ([6c4f738](https://github.com/Nakarmi23/cronos-time-keeper/commit/6c4f738e4cef9b3ebf8e435abd1913183e927e01))
* **ui:** give the Entries pane most of the Track view ([612d152](https://github.com/Nakarmi23/cronos-time-keeper/commit/612d152d6c19d2cb840c80c4994180b83c28a49e))
* **ui:** give the left column a quarter of the width, capped at 40 ([8aba0da](https://github.com/Nakarmi23/cronos-time-keeper/commit/8aba0da7bfaaeefa6a8bb26d120204c307237dea))
* **ui:** highlight the newest Message batch ([fc38e1d](https://github.com/Nakarmi23/cronos-time-keeper/commit/fc38e1d43a839d4ff4cb2c712e64503408ded91f)), closes [#72](https://github.com/Nakarmi23/cronos-time-keeper/issues/72)
* **ui:** keep focus in place when enter narrows the next pane ([f77ed6e](https://github.com/Nakarmi23/cronos-time-keeper/commit/f77ed6efc825450bed990f9bd8652319ff07ca48))
* **ui:** label the dialog's left and right keys like up and down ([7acadce](https://github.com/Nakarmi23/cronos-time-keeper/commit/7acadce5d849cb0e62350a60e0dd271939a6a4d6))
* **ui:** lay Detail out as a header over two columns of fields ([7525b78](https://github.com/Nakarmi23/cronos-time-keeper/commit/7525b784788c758177d535a3f85a179bf7a299a9))
* **ui:** lay out Clients and Projects as sidebar lists ([0eb0785](https://github.com/Nakarmi23/cronos-time-keeper/commit/0eb0785c98c627c60296cff2718388bf0d6a8f77))
* **ui:** lay out the hint bar like lualine ([f207206](https://github.com/Nakarmi23/cronos-time-keeper/commit/f207206752bbda7dac58a70a8d9fc5aea5aaff4a))
* **ui:** lead Detail with the ID and Slug, and end with notes ([ee0e239](https://github.com/Nakarmi23/cronos-time-keeper/commit/ee0e2395135b7e4225b3951b2f3b6bdeac907823))
* **ui:** list a Client's Projects in Detail instead of counting them ([12a4658](https://github.com/Nakarmi23/cronos-time-keeper/commit/12a46581aecf8887a8069dbe0a6648f6855a1761))
* **ui:** list Entries by day with day and week totals ([8c2c11b](https://github.com/Nakarmi23/cronos-time-keeper/commit/8c2c11b74528d91116e64fd458c628d6d3341f97)), closes [#88](https://github.com/Nakarmi23/cronos-time-keeper/issues/88)
* **ui:** list only a few of a Client's Projects in Detail ([ab18e48](https://github.com/Nakarmi23/cronos-time-keeper/commit/ab18e483fee8015fbb62c53d66247995d7a73740))
* **ui:** log reload errors once, and their recovery ([c2fc5e8](https://github.com/Nakarmi23/cronos-time-keeper/commit/c2fc5e85680cc87d1a693b470ee2e5ebf59b4d3d)), closes [#73](https://github.com/Nakarmi23/cronos-time-keeper/issues/73)
* **ui:** log warnings in Messages instead of alerting them ([1b21789](https://github.com/Nakarmi23/cronos-time-keeper/commit/1b21789fa5205a30a4423405f0f831323811c01f)), closes [#75](https://github.com/Nakarmi23/cronos-time-keeper/issues/75)
* **ui:** mark the row each list's neighbour is narrowed to ([0847d2b](https://github.com/Nakarmi23/cronos-time-keeper/commit/0847d2b0d861ebeb37db0ab12544ed6ab83cd8fd)), closes [#118](https://github.com/Nakarmi23/cronos-time-keeper/issues/118)
* **ui:** merge repeated Message batches and keep the newest 500 ([23ad19b](https://github.com/Nakarmi23/cronos-time-keeper/commit/23ad19b9b8a0518d607809a2a34898b413264aba))
* **ui:** narrow Entries to No Project ([e05bf1f](https://github.com/Nakarmi23/cronos-time-keeper/commit/e05bf1f49d5a2dda897c7b403ee49c921db6994a)), closes [#94](https://github.com/Nakarmi23/cronos-time-keeper/issues/94)
* **ui:** narrow Projects and Entries from the Clients pane ([27e0dcf](https://github.com/Nakarmi23/cronos-time-keeper/commit/27e0dcfb2da9192a2d93669d892d00016aca9812)), closes [#25](https://github.com/Nakarmi23/cronos-time-keeper/issues/25)
* **ui:** narrow the Track view's left column to a third ([6aae079](https://github.com/Nakarmi23/cronos-time-keeper/commit/6aae07925f4785015523df348352528bcee812c9))
* **ui:** one-line hint bar with mode tag and ? help popup ([0a14992](https://github.com/Nakarmi23/cronos-time-keeper/commit/0a14992761922e74b114e202ea7fc4105daa95f5)), closes [#27](https://github.com/Nakarmi23/cronos-time-keeper/issues/27)
* **ui:** open add and edit forms as popups over the layout ([0ade078](https://github.com/Nakarmi23/cronos-time-keeper/commit/0ade078b4d989bf0af5772fd9e9a9973bd5821c4)), closes [#28](https://github.com/Nakarmi23/cronos-time-keeper/issues/28)
* **ui:** reload the panes when the data changes elsewhere ([8cc0217](https://github.com/Nakarmi23/cronos-time-keeper/commit/8cc0217be722d4d5a657854f2e9a7e3fbd9a50fe)), closes [#33](https://github.com/Nakarmi23/cronos-time-keeper/issues/33)
* **ui:** replace status bar news with an unread Messages badge ([03fdaed](https://github.com/Nakarmi23/cronos-time-keeper/commit/03fdaed6263a86df1e515dae16fcc281b47359a9)), closes [#74](https://github.com/Nakarmi23/cronos-time-keeper/issues/74)
* **ui:** replace the tabs with the Track view's panel layout ([aa49a6b](https://github.com/Nakarmi23/cronos-time-keeper/commit/aa49a6b2796f5a3f70b64c4d6b4c3322484e82ba)), closes [#23](https://github.com/Nakarmi23/cronos-time-keeper/issues/23)
* **ui:** run Entries on to the bottom edge of its pane ([f422dcb](https://github.com/Nakarmi23/cronos-time-keeper/commit/f422dcb00c16303efb7849a22e5723589a8b16c5))
* **ui:** scroll lists in their panes with vim motions ([1ed49df](https://github.com/Nakarmi23/cronos-time-keeper/commit/1ed49dfe550bf0110099cc1d9804782dc2f5c9f6)), closes [#24](https://github.com/Nakarmi23/cronos-time-keeper/issues/24)
* **ui:** select rows in visual mode to archive, restore or delete together ([e97cbda](https://github.com/Nakarmi23/cronos-time-keeper/commit/e97cbdad995a41f02fad8bd0d721387104d686ba)), closes [#29](https://github.com/Nakarmi23/cronos-time-keeper/issues/29)
* **ui:** show 12h times in the TUI and switch live ([3665e1a](https://github.com/Nakarmi23/cronos-time-keeper/commit/3665e1a44841add531596242a5ac16c31851e759)), closes [#115](https://github.com/Nakarmi23/cronos-time-keeper/issues/115)
* **ui:** show a Client's or Project's ID in Detail ([543b30c](https://github.com/Nakarmi23/cronos-time-keeper/commit/543b30c67b16033ba6c03ad1c1b55da7a59742fd))
* **ui:** show a scrollbar on a pane whose list runs past it ([ebc264f](https://github.com/Nakarmi23/cronos-time-keeper/commit/ebc264f0894a3d8d6a14968f6fcadf30e452eb1f))
* **ui:** show an Entry in Detail, with its amount ([3cb83db](https://github.com/Nakarmi23/cronos-time-keeper/commit/3cb83dbe6c2452787a562d31bd45b4d79e3cd938)), closes [#93](https://github.com/Nakarmi23/cronos-time-keeper/issues/93)
* **ui:** show Clients and Projects as two-line cards ([4c38124](https://github.com/Nakarmi23/cronos-time-keeper/commit/4c3812438d0500737986720d9a3b55cc140251f3))
* **ui:** show each dialog button's shortcut and h/l in the help line ([87d0d60](https://github.com/Nakarmi23/cronos-time-keeper/commit/87d0d6053b0cbd686833e1e89e518a941207d8b8))
* **ui:** show each Entry as a two-line card ([4c74480](https://github.com/Nakarmi23/cronos-time-keeper/commit/4c74480f3a3b5ec2e12c8ef6fbdf915cc305a52a))
* **ui:** show news in the status bar and warnings and errors in a popup ([0bec031](https://github.com/Nakarmi23/cronos-time-keeper/commit/0bec0317255f63fea94050f6c34c028f6fe945a9)), closes [#28](https://github.com/Nakarmi23/cronos-time-keeper/issues/28)
* **ui:** show the date on a Message batch after a day change ([988bbe9](https://github.com/Nakarmi23/cronos-time-keeper/commit/988bbe9e49eedd44aaae1b88fca0014b60d5e344)), closes [#71](https://github.com/Nakarmi23/cronos-time-keeper/issues/71)
* **ui:** show the running Timer in the status bar, and S to stop it ([43777da](https://github.com/Nakarmi23/cronos-time-keeper/commit/43777daed585e4767ed4eb1b83f40fb099bfb9dc)), closes [#87](https://github.com/Nakarmi23/cronos-time-keeper/issues/87)
* **ui:** show the time with dates in Detail ([74ffe7c](https://github.com/Nakarmi23/cronos-time-keeper/commit/74ffe7c7e82defae70ec30c7b3f4948d48959fb6))
* **ui:** show warnings about what was already done in the alert popup ([1f75d65](https://github.com/Nakarmi23/cronos-time-keeper/commit/1f75d6528ff974d5dbe77367a12dcd5be5df948f))
* **ui:** show when a Client or Project was created, and if archived ([4a84cb5](https://github.com/Nakarmi23/cronos-time-keeper/commit/4a84cb55a4a2e52580167828ac0612b5eeef974e))
* **ui:** start a Timer from a Start popup on s, with a Project picker ([5213033](https://github.com/Nakarmi23/cronos-time-keeper/commit/5213033e1139e41d8337e11719ce8972976182f5)), closes [#89](https://github.com/Nakarmi23/cronos-time-keeper/issues/89)
* **ui:** start Clients on All, and make All clear the narrowing ([361e26e](https://github.com/Nakarmi23/cronos-time-keeper/commit/361e26e86503d5bddd4950d96558c91f6db2e518))
* **ui:** tighten the gaps in Entries ([86d25e8](https://github.com/Nakarmi23/cronos-time-keeper/commit/86d25e8be9d0e9dd9806c7fa9392133a7f784b0a))
* **ui:** toggle archived items with . instead of v ([f9c7625](https://github.com/Nakarmi23/cronos-time-keeper/commit/f9c7625d509a0308e44562111b575e99e1228984)), closes [#27](https://github.com/Nakarmi23/cronos-time-keeper/issues/27)
* **ui:** visual mode on Entries: delete, flip Billable, move ([e46c07b](https://github.com/Nakarmi23/cronos-time-keeper/commit/e46c07bafa9cb7925bd6ca1586cb45d967551f9e)), closes [#92](https://github.com/Nakarmi23/cronos-time-keeper/issues/92)
* **ui:** warn in a popup when archiving or restoring one row changes nothing ([6383f2c](https://github.com/Nakarmi23/cronos-time-keeper/commit/6383f2cc64e93a05d0b6adaab50432fb223d3ad8))
* **ui:** wrap the help line instead of cutting off keys ([93f3b45](https://github.com/Nakarmi23/cronos-time-keeper/commit/93f3b4596a665cc2af2ae850b3594839d6ec6967))


### Bug Fixes

* **cli:** check the errors of MarkFlagRequired and test cleanups ([2c38904](https://github.com/Nakarmi23/cronos-time-keeper/commit/2c38904d35849fa2700f119ef14190046cb23e1b))
* **cli:** create no files for commands that only print ([c92ae15](https://github.com/Nakarmi23/cronos-time-keeper/commit/c92ae152e27a05025537a38ada56ab19e5de0c29)), closes [#141](https://github.com/Nakarmi23/cronos-time-keeper/issues/141)
* **cli:** honour --billable=false and --no-billable=false ([54ac705](https://github.com/Nakarmi23/cronos-time-keeper/commit/54ac7054cc09326a6b3e5ea318e91aceb6b6809c))
* **cli:** label the project list's rate column EFFECTIVE RATE ([f44b60d](https://github.com/Nakarmi23/cronos-time-keeper/commit/f44b60d739563c0bc82c3fa0d92156729e07cc88))
* **config:** check hand-written values when loading the config ([b1b19ae](https://github.com/Nakarmi23/cronos-time-keeper/commit/b1b19ae481a6b08da18bad891eda2a29181ad5a4))
* **config:** warn instead of failing when defaults can't be saved ([8de9438](https://github.com/Nakarmi23/cronos-time-keeper/commit/8de94382c2e43e890fec04a0102feb36f530441d))
* name a Timer that needs a Description by when it ran, not its ID ([c68dd1e](https://github.com/Nakarmi23/cronos-time-keeper/commit/c68dd1ea3fac1be281bffb7d9643cf640b308786))
* **service:** keep Project Rates' numbers when a Client's Currency changes ([124334d](https://github.com/Nakarmi23/cronos-time-keeper/commit/124334de45b178db8d7cbc3f5eca68a9b9e928d3))
* **service:** name an overlapping Entry's times to the second ([9c85bef](https://github.com/Nakarmi23/cronos-time-keeper/commit/9c85befabc6d26d4eb948c53f55472dd6fa43dfe))
* **service:** refuse an archived Project before asking for a Description ([cca4779](https://github.com/Nakarmi23/cronos-time-keeper/commit/cca47794896bf868e0cd6b276a5977698aa7b92a))
* show overlap warnings' dates in date_format ([540315c](https://github.com/Nakarmi23/cronos-time-keeper/commit/540315c814ff4e0b40bbc3b54799216b7bef5753)), closes [#112](https://github.com/Nakarmi23/cronos-time-keeper/issues/112)
* **ui:** colour the hint bar's keys so they stand out from their actions ([14004ab](https://github.com/Nakarmi23/cronos-time-keeper/commit/14004ab807bb5140dd21e3c3d79f0f5105d84f4c))
* **ui:** count the whole narrowing in the Entries week total, whatever the search ([5aa4d21](https://github.com/Nakarmi23/cronos-time-keeper/commit/5aa4d21945c6921fcbb55eaac4758d3fa5056c20))
* **ui:** keep a blank line under each pane's title ([212834d](https://github.com/Nakarmi23/cronos-time-keeper/commit/212834dd9bc4e505e7020efec433de70ddd62f87))
* **ui:** keep popup buttons readable in any terminal theme ([375fedc](https://github.com/Nakarmi23/cronos-time-keeper/commit/375fedc3f03c3b7b872084d07035abe649f38871))
* **ui:** keep the count of a Client's other Projects inside Detail ([bd2a087](https://github.com/Nakarmi23/cronos-time-keeper/commit/bd2a087d4ec9d8aaef3ea82dbfe8ad93eb83023f))
* **ui:** keep the hint bar readable in any terminal theme ([958a970](https://github.com/Nakarmi23/cronos-time-keeper/commit/958a970738eb0a17c1e1552b667c687ec56f95c0))
* **ui:** point an empty narrowed search at esc, not x ([2f7d394](https://github.com/Nakarmi23/cronos-time-keeper/commit/2f7d39450402cc2407cfb4bda936b5d3bb7e328d))
* **ui:** schedule the Timer tick before returning the model ([43e1727](https://github.com/Nakarmi23/cronos-time-keeper/commit/43e172717188e5531bd692e916e5c3cb423e19a1))
* **ui:** show the first day's header in Entries on open ([0ef0141](https://github.com/Nakarmi23/cronos-time-keeper/commit/0ef01410469c3cf1e0438b486213e545310d7305))
* **ui:** start on the narrowed Client's own first Project, not a search for its name ([53b8c6e](https://github.com/Nakarmi23/cronos-time-keeper/commit/53b8c6e5d02f4cdf2efbb10fbfd5baf7e6251f55))
* **ui:** treat any key but y as no at the Client delete prompt ([0438f4a](https://github.com/Nakarmi23/cronos-time-keeper/commit/0438f4af3f288042269d83b3baafb4699ab12417))


### Performance

* **service:** check for archived Clients and Projects with an existence query ([44e6950](https://github.com/Nakarmi23/cronos-time-keeper/commit/44e69508ea926f92aea4ae159e6f1427431ef4d9)), closes [#39](https://github.com/Nakarmi23/cronos-time-keeper/issues/39)
* **service:** load each Project's Client in the same query ([03db96d](https://github.com/Nakarmi23/cronos-time-keeper/commit/03db96dfc761f08d2f1607e7dfe50e584a35ce3d)), closes [#37](https://github.com/Nakarmi23/cronos-time-keeper/issues/37)
* **service:** report only other processes' commits as data changes ([d2f670b](https://github.com/Nakarmi23/cronos-time-keeper/commit/d2f670b2ab3fc0c057f889fca069554ed27ec62f)), closes [#61](https://github.com/Nakarmi23/cronos-time-keeper/issues/61)
* **service:** use indexes for Client-scoped and by-name Project lookups ([cb63252](https://github.com/Nakarmi23/cronos-time-keeper/commit/cb63252ba4aecc760159a2b46d91183887e09dc0)), closes [#38](https://github.com/Nakarmi23/cronos-time-keeper/issues/38)
* **ui:** fetch only the selected Client's Project preview for Detail ([e6b0d04](https://github.com/Nakarmi23/cronos-time-keeper/commit/e6b0d04b758e0ed7d63e5ab551a70bba5c8bc693))
* **ui:** hold the add and edit forms by pointer ([89bb0cf](https://github.com/Nakarmi23/cronos-time-keeper/commit/89bb0cf5f0dcfbb05a74fda0f099cd801305d270))
* **ui:** reload Clients only after writes that can change them ([3c035da](https://github.com/Nakarmi23/cronos-time-keeper/commit/3c035da338e6fafc418870392020ceaaadecf911))
* **ui:** render the Message history only when it changes ([5104807](https://github.com/Nakarmi23/cronos-time-keeper/commit/5104807338bafa7e25976480fc85bb4f4d868845))


### Build and Dependencies

* build release binaries with GoReleaser ([81fff56](https://github.com/Nakarmi23/cronos-time-keeper/commit/81fff56836aae95cdf9203b746079e43f90f1506)), closes [#146](https://github.com/Nakarmi23/cronos-time-keeper/issues/146)
* **deps:** bump the go-modules group with 8 updates ([1c92757](https://github.com/Nakarmi23/cronos-time-keeper/commit/1c92757c17de6bd8963f45f208ea350cd32c6d12))
* mark spf13/pflag as a direct dependency ([87c2d11](https://github.com/Nakarmi23/cronos-time-keeper/commit/87c2d11b89b5c4feb62ecfef7918c2ff682847e6))
