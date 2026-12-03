CREATE TABLE `departemen` (
  `dep_id` char(4) NOT NULL,
  `nama` varchar(50) NOT NULL,
  PRIMARY KEY (`dep_id`) USING BTREE,
  KEY `nama` (`nama`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=latin1 COLLATE=latin1_swedish_ci ROW_FORMAT=DYNAMIC;
